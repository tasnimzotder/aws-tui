package ecr

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	awsecr "tasnim.dev/aws-tui/internal/aws/ecr"
	"tasnim.dev/aws-tui/internal/cache"
)

func TestListView_RendersCachedThenRevalidates(t *testing.T) {
	db, err := cache.NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()

	seed, err := cache.Encode([]awsecr.ECRRepo{{Name: "cached-repo"}},
		func(r awsecr.ECRRepo) string { return r.Name },
		func(r awsecr.ECRRepo) string { return r.Name })
	require.NoError(t, err)
	require.NoError(t, db.ReplaceResources(ctx, "ecr", "r", "p", seed, 300))

	mock := &mockECRClient{repos: []awsecr.ECRRepo{{Name: "fresh-repo"}}}
	lv := NewListView(mock, nil, "r", "p", db)

	cmd := lv.Init()
	assert.Contains(t, lv.View().Content, "cached-repo", "cached data paints immediately")

	var m tea.Model = lv
	for cmd != nil {
		m, cmd = m.Update(cmd())
	}
	assert.Contains(t, m.(*ListView).View().Content, "fresh-repo")

	stored, err := db.GetResources(ctx, "ecr", "r", "p")
	require.NoError(t, err)
	got, err := cache.Decode[awsecr.ECRRepo](stored)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "fresh-repo", got[0].Name)
}
