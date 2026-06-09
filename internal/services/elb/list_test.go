package elb

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	awselb "tasnim.dev/aws-tui/internal/aws/elb"
	"tasnim.dev/aws-tui/internal/cache"
)

func TestListView_RendersCachedThenRevalidates(t *testing.T) {
	db, err := cache.NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()

	seed, err := cache.Encode([]awselb.ELBLoadBalancer{{ARN: "arn-cached", Name: "old-lb"}},
		func(lb awselb.ELBLoadBalancer) string { return lb.ARN },
		func(lb awselb.ELBLoadBalancer) string { return lb.Name })
	require.NoError(t, err)
	require.NoError(t, db.ReplaceResources(ctx, "elb", "r", "p", seed, 300))

	client := awselb.NewClient(&mockELBAPI{lbs: []elbtypes.LoadBalancer{
		{LoadBalancerArn: awssdk.String("arn-fresh"), LoadBalancerName: awssdk.String("fresh-lb")},
	}})
	lv := NewListView(client, nil, "r", "p", db)

	cmd := lv.Init()
	assert.Contains(t, lv.View().Content, "old-lb", "cached load balancer paints immediately")

	var m tea.Model = lv
	for cmd != nil {
		m, cmd = m.Update(cmd())
	}
	assert.Contains(t, m.(*ListView).View().Content, "fresh-lb")

	stored, err := db.GetResources(ctx, "elb", "r", "p")
	require.NoError(t, err)
	got, err := cache.Decode[awselb.ELBLoadBalancer](stored)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "arn-fresh", got[0].ARN)
}
