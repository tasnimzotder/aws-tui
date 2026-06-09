package iam

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	awsiam "tasnim.dev/aws-tui/internal/aws/iam"
)

func key(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r} }

func manyPolicies(n int) []awsiam.IAMPolicy {
	ps := make([]awsiam.IAMPolicy, n)
	for i := range ps {
		ps[i] = awsiam.IAMPolicy{
			Name: fmt.Sprintf("policy-%03d", i),
			ARN:  fmt.Sprintf("arn:aws:iam::aws:policy/policy-%03d", i),
		}
	}
	return ps
}

// After a resize, switching to a non-active tab must still render a windowed
// table — every tab's table needs to be sized, not just the active one.
func TestListView_InactiveTabIsWindowedAfterResize(t *testing.T) {
	lv := NewListView(&mockClient{}, nil)

	var m tea.Model = lv
	m, _ = m.Update(policiesMsg{policies: manyPolicies(100)})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 50})
	m, _ = m.Update(key('3')) // jump to Policies tab

	view := m.(*ListView).View().Content
	assert.True(t, strings.Contains(view, "policy-000"), "first policy should be visible")
	assert.False(t, strings.Contains(view, "policy-099"), "table must be windowed, not render all 100 rows")
}
