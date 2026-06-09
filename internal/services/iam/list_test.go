package iam

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	awsiam "tasnim.dev/aws-tui/internal/aws/iam"
	"tasnim.dev/aws-tui/internal/cache"
)

// Each IAM tab caches under its own key; switching to a tab shows cached data
// instantly and then revalidates and re-saves.
func TestListView_CachesPerTab(t *testing.T) {
	db, err := cache.NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()

	seed, err := cache.Encode([]awsiam.IAMPolicy{{Name: "cached-pol", ARN: "arn:cached"}},
		func(p awsiam.IAMPolicy) string { return p.ARN },
		func(p awsiam.IAMPolicy) string { return p.Name })
	require.NoError(t, err)
	require.NoError(t, db.ReplaceResources(ctx, "iam:policies", "r", "p", seed, 300))

	mock := &mockClient{policies: []awsiam.IAMPolicy{{Name: "fresh-pol", ARN: "arn:fresh"}}}
	lv := NewListView(mock, nil, "r", "p", db)

	m := runAll(tea.Model(lv), lv.Init()) // load Users tab
	m, cmd := m.Update(key('3'))          // switch to Policies

	assert.Contains(t, m.(*ListView).View().Content, "cached-pol", "cached policies show immediately")

	m = runAll(m, cmd) // revalidate
	assert.Contains(t, m.(*ListView).View().Content, "fresh-pol")

	stored, err := db.GetResources(ctx, "iam:policies", "r", "p")
	require.NoError(t, err)
	got, err := cache.Decode[awsiam.IAMPolicy](stored)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "arn:fresh", got[0].ARN)
}

func key(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r} }

// A failed revalidation of a tab must keep its cached rows, not show an error.
func TestListView_TabKeepsCachedDataOnError(t *testing.T) {
	db, err := cache.NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()

	seed, err := cache.Encode([]awsiam.IAMPolicy{{Name: "cached-pol", ARN: "arn:cached"}},
		func(p awsiam.IAMPolicy) string { return p.ARN },
		func(p awsiam.IAMPolicy) string { return p.Name })
	require.NoError(t, err)
	require.NoError(t, db.ReplaceResources(ctx, "iam:policies", "r", "p", seed, 300))

	mock := &mockClient{err: assert.AnError} // every list call fails
	lv := NewListView(mock, nil, "r", "p", db)

	m := runAll(tea.Model(lv), lv.Init()) // Users tab (no cache) errors
	m, cmd := m.Update(key('3'))          // switch to Policies (cache hit)
	m = runAll(m, cmd)                    // Policies revalidation fails

	view := m.(*ListView).View().Content
	assert.Contains(t, view, "cached-pol", "stale policies preserved on error")
	assert.NotContains(t, view, "Error")
}

// runAll executes a command and feeds the resulting messages back into the
// model, recursing through batches, so async fetch→message→save flows complete.
func runAll(m tea.Model, cmd tea.Cmd) tea.Model {
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			m = runAll(m, c)
		}
		return m
	}
	var next tea.Cmd
	m, next = m.Update(msg)
	return runAll(m, next)
}

// drain executes a command and recursively executes any batched sub-commands,
// so fetch closures actually run (tea.Batch otherwise just returns a BatchMsg).
func drain(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			drain(c)
		}
	}
}

// Opening IAM must not eagerly fetch every tab — the Policies list alone can be
// 1000+ AWS-managed policies. Only the active (Users) tab loads on Init.
func TestListView_InitOnlyLoadsActiveTab(t *testing.T) {
	mock := &mockClient{}
	lv := NewListView(mock, nil, "", "", nil)

	drain(lv.Init())

	assert.Equal(t, 1, mock.usersCalls, "active tab loads on init")
	assert.Equal(t, 0, mock.rolesCalls, "roles load lazily on tab switch")
	assert.Equal(t, 0, mock.policiesCalls, "policies load lazily on tab switch")
}

// Switching to a tab for the first time triggers exactly one fetch for it.
func TestListView_SwitchingTabLoadsItLazily(t *testing.T) {
	mock := &mockClient{policies: manyPolicies(3)}
	lv := NewListView(mock, nil, "", "", nil)
	drain(lv.Init()) // loads users only

	var m tea.Model = lv
	_, cmd := m.Update(key('3')) // jump to Policies tab
	drain(cmd)

	assert.Equal(t, 1, mock.policiesCalls, "policies fetched on first activation")

	// Switching away and back must not refetch an already-loaded tab.
	_, cmd = m.Update(key('1')) // back to Users
	drain(cmd)
	_, cmd = m.Update(key('3')) // Policies again
	drain(cmd)
	assert.Equal(t, 1, mock.policiesCalls, "loaded tab is not refetched")
}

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
	lv := NewListView(&mockClient{}, nil, "", "", nil)

	var m tea.Model = lv
	m, _ = m.Update(policiesMsg{policies: manyPolicies(100)})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 50})
	m, _ = m.Update(key('3')) // jump to Policies tab

	view := m.(*ListView).View().Content
	assert.True(t, strings.Contains(view, "policy-000"), "first policy should be visible")
	assert.False(t, strings.Contains(view, "policy-099"), "table must be windowed, not render all 100 rows")
}
