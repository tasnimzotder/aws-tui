package vpc

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	awsvpc "tasnim.dev/aws-tui/internal/aws/vpc"
	"tasnim.dev/aws-tui/internal/cache"
)

func TestListView_RendersCachedThenRevalidates(t *testing.T) {
	db, err := cache.NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()

	seed, err := cache.Encode([]awsvpc.VPCInfo{{VPCID: "vpc-cached", Name: "old"}},
		func(v awsvpc.VPCInfo) string { return v.VPCID },
		func(v awsvpc.VPCInfo) string { return v.Name })
	require.NoError(t, err)
	require.NoError(t, db.ReplaceResources(ctx, "vpc", "r", "p", seed, 300))

	mock := &mockVPCClient{vpcs: []awsvpc.VPCInfo{{VPCID: "vpc-fresh", Name: "new"}}}
	lv := NewListView(mock, nil, "r", "p", db)

	cmd := lv.Init()
	assert.Contains(t, lv.View().Content, "vpc-cached")

	var m tea.Model = lv
	for cmd != nil {
		m, cmd = m.Update(cmd())
	}
	assert.Contains(t, m.(*ListView).View().Content, "vpc-fresh")

	stored, err := db.GetResources(ctx, "vpc", "r", "p")
	require.NoError(t, err)
	got, err := cache.Decode[awsvpc.VPCInfo](stored)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "vpc-fresh", got[0].VPCID)
}
