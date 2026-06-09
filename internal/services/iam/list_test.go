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
	lv := NewListView(mock, nil)

	drain(lv.Init())

	assert.Equal(t, 1, mock.usersCalls, "active tab loads on init")
	assert.Equal(t, 0, mock.rolesCalls, "roles load lazily on tab switch")
	assert.Equal(t, 0, mock.policiesCalls, "policies load lazily on tab switch")
}

// Switching to a tab for the first time triggers exactly one fetch for it.
func TestListView_SwitchingTabLoadsItLazily(t *testing.T) {
	mock := &mockClient{policies: manyPolicies(3)}
	lv := NewListView(mock, nil)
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
	lv := NewListView(&mockClient{}, nil)

	var m tea.Model = lv
	m, _ = m.Update(policiesMsg{policies: manyPolicies(100)})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 50})
	m, _ = m.Update(key('3')) // jump to Policies tab

	view := m.(*ListView).View().Content
	assert.True(t, strings.Contains(view, "policy-000"), "first policy should be visible")
	assert.False(t, strings.Contains(view, "policy-099"), "table must be windowed, not render all 100 rows")
}
