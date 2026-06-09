package ec2

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	awsec2 "tasnim.dev/aws-tui/internal/aws/ec2"
)

func strptr(s string) *string { return &s }

// mockEC2 serves instances one page at a time so streaming can be exercised.
type mockEC2 struct {
	pages  [][]awsec2.EC2Instance
	tokens []*string
	idx    int
}

func (m *mockEC2) ListInstancesPage(_ context.Context, _ *string) ([]awsec2.EC2Instance, awsec2.EC2Summary, *string, error) {
	i := m.idx
	m.idx++
	return m.pages[i], awsec2.EC2Summary{}, m.tokens[i], nil
}

func (m *mockEC2) ListInstances(context.Context) ([]awsec2.EC2Instance, awsec2.EC2Summary, error) {
	return nil, awsec2.EC2Summary{}, nil
}

func (m *mockEC2) GetInstanceVolumes(context.Context, []string) ([]awsec2.EBSVolume, error) {
	return nil, nil
}

// The list must paint the first page immediately and keep streaming the rest,
// rather than blocking until every page is fetched.
func TestListView_StreamsPages(t *testing.T) {
	mock := &mockEC2{
		pages: [][]awsec2.EC2Instance{
			{{InstanceID: "i-000"}, {InstanceID: "i-001"}},
			{{InstanceID: "i-002"}, {InstanceID: "i-003"}},
		},
		tokens: []*string{strptr("page2"), nil},
	}
	lv := NewListView(mock, nil, "us-east-1", "default")

	var m tea.Model = lv
	// First page arrives.
	m, cmd := m.Update(lv.Init()())
	view := m.(*ListView).View().Content
	assert.Contains(t, view, "i-000", "first page should be visible immediately")
	assert.NotContains(t, view, "i-002", "second page not fetched yet")
	require.NotNil(t, cmd, "a command to fetch the next page should be returned")

	// Drain the remaining pages.
	for cmd != nil {
		m, cmd = m.Update(cmd())
	}
	view = m.(*ListView).View().Content
	assert.True(t, strings.Contains(view, "i-000") && strings.Contains(view, "i-003"),
		"all streamed pages should be present")
}
