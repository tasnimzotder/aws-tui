package s3

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	awss3 "tasnim.dev/aws-tui/internal/aws/s3"
)

// Buckets must paint immediately (no region), then regions stream in via an
// async follow-up rather than blocking the first paint on N location lookups.
func TestListView_ResolvesRegionsAsync(t *testing.T) {
	mock := &mockClient{
		buckets:  []awss3.S3Bucket{{Name: "b1"}, {Name: "b2"}},
		resolved: []awss3.S3Bucket{{Name: "b1", Region: "eu-west-1"}, {Name: "b2", Region: "us-east-1"}},
	}
	lv := NewListView(mock, nil)

	var m tea.Model = lv
	m, cmd := m.Update(lv.Init()()) // bucketsMsg

	view := m.(*ListView).View().Content
	assert.Contains(t, view, "b1", "buckets visible immediately")
	assert.NotContains(t, view, "eu-west-1", "regions not resolved on the hot path")
	require.NotNil(t, cmd, "region resolution should be kicked off asynchronously")

	for cmd != nil {
		m, cmd = m.Update(cmd())
	}
	view = m.(*ListView).View().Content
	assert.True(t, strings.Contains(view, "eu-west-1") && strings.Contains(view, "us-east-1"),
		"regions appear after async resolution")
	assert.Equal(t, 1, mock.resolveCalls)
}
