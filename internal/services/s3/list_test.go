package s3

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	awss3 "tasnim.dev/aws-tui/internal/aws/s3"
	"tasnim.dev/aws-tui/internal/cache"
)

// A failed revalidation must keep showing cached buckets, not blank to an error.
func TestListView_KeepsCachedDataOnError(t *testing.T) {
	db, err := cache.NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()

	seed, err := cache.Encode([]awss3.S3Bucket{{Name: "cached-bucket", Region: "eu-west-1"}},
		func(b awss3.S3Bucket) string { return b.Name },
		func(b awss3.S3Bucket) string { return b.Name })
	require.NoError(t, err)
	require.NoError(t, db.ReplaceResources(ctx, "s3", "r", "p", seed, 300))

	mock := &mockClient{err: assert.AnError} // ListBuckets fails
	lv := NewListView(mock, nil, "r", "p", db)

	cmd := lv.Init() // paints cached
	var m tea.Model = lv
	m, _ = m.Update(cmd()) // bucketsMsg carrying the error

	view := m.(*ListView).View().Content
	assert.Contains(t, view, "cached-bucket", "stale data preserved on refresh error")
	assert.NotContains(t, view, "Error")
}

func TestListView_RendersCachedThenRevalidates(t *testing.T) {
	db, err := cache.NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()

	seed, err := cache.Encode([]awss3.S3Bucket{{Name: "cached-bucket", Region: "eu-west-1"}},
		func(b awss3.S3Bucket) string { return b.Name },
		func(b awss3.S3Bucket) string { return b.Name })
	require.NoError(t, err)
	require.NoError(t, db.ReplaceResources(ctx, "s3", "r", "p", seed, 300))

	mock := &mockClient{
		buckets:  []awss3.S3Bucket{{Name: "fresh-bucket"}},
		resolved: []awss3.S3Bucket{{Name: "fresh-bucket", Region: "us-east-1"}},
	}
	lv := NewListView(mock, nil, "r", "p", db)

	cmd := lv.Init()
	assert.Contains(t, lv.View().Content, "cached-bucket", "cached buckets paint immediately")

	var m tea.Model = lv
	for cmd != nil {
		m, cmd = m.Update(cmd())
	}
	view := m.(*ListView).View().Content
	assert.True(t, strings.Contains(view, "fresh-bucket") && strings.Contains(view, "us-east-1"))

	stored, err := db.GetResources(ctx, "s3", "r", "p")
	require.NoError(t, err)
	got, err := cache.Decode[awss3.S3Bucket](stored)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "fresh-bucket", got[0].Name)
}

// Buckets must paint immediately (no region), then regions stream in via an
// async follow-up rather than blocking the first paint on N location lookups.
func TestListView_ResolvesRegionsAsync(t *testing.T) {
	mock := &mockClient{
		buckets:  []awss3.S3Bucket{{Name: "b1"}, {Name: "b2"}},
		resolved: []awss3.S3Bucket{{Name: "b1", Region: "eu-west-1"}, {Name: "b2", Region: "us-east-1"}},
	}
	lv := NewListView(mock, nil, "r", "p", nil)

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
