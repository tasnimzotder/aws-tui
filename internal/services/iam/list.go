package iam

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	awsiam "tasnim.dev/aws-tui/internal/aws/iam"
	"tasnim.dev/aws-tui/internal/plugin"
	"tasnim.dev/aws-tui/internal/ui"
)

// Fetch result messages.
type usersMsg struct {
	users []awsiam.IAMUser
	err   error
}

type rolesMsg struct {
	roles []awsiam.IAMRole
	err   error
}

type policiesMsg struct {
	policies []awsiam.IAMPolicy
	err      error
}

// ListView displays IAM resources in a tabbed table view.
type ListView struct {
	client IAMClient
	router plugin.Router

	tabs     ui.TabController
	users    ui.TableView[awsiam.IAMUser]
	roles    ui.TableView[awsiam.IAMRole]
	policies ui.TableView[awsiam.IAMPolicy]

	loaded  [3]bool
	loading [3]bool
	errs    [3]error
}

const (
	tabUsers = iota
	tabRoles
	tabPolicies
)

// NewListView creates a new IAM ListView with tabs for Users, Roles, and Policies.
func NewListView(client IAMClient, router plugin.Router) *ListView {
	userCols := []ui.Column[awsiam.IAMUser]{
		{Title: "Name", Width: 24, Field: func(u awsiam.IAMUser) string { return u.Name }},
		{Title: "Created", Width: 12, Field: func(u awsiam.IAMUser) string {
			if u.CreatedAt.IsZero() {
				return "-"
			}
			return u.CreatedAt.Format("2006-01-02")
		}},
		{Title: "ARN", Width: 48, Field: func(u awsiam.IAMUser) string { return u.ARN }},
		{Title: "Path", Width: 16, Field: func(u awsiam.IAMUser) string { return u.Path }},
	}

	roleCols := []ui.Column[awsiam.IAMRole]{
		{Title: "Name", Width: 30, Field: func(r awsiam.IAMRole) string { return r.Name }},
		{Title: "Created", Width: 12, Field: func(r awsiam.IAMRole) string {
			if r.CreatedAt.IsZero() {
				return "-"
			}
			return r.CreatedAt.Format("2006-01-02")
		}},
		{Title: "Description", Width: 40, Field: func(r awsiam.IAMRole) string { return r.Description }},
	}

	policyCols := []ui.Column[awsiam.IAMPolicy]{
		{Title: "Name", Width: 30, Field: func(p awsiam.IAMPolicy) string { return p.Name }},
		{Title: "ARN", Width: 48, Field: func(p awsiam.IAMPolicy) string { return p.ARN }},
		{Title: "Attached", Width: 10, Field: func(p awsiam.IAMPolicy) string {
			return fmt.Sprintf("%d", p.AttachmentCount)
		}},
	}

	return &ListView{
		client:   client,
		router:   router,
		tabs:     ui.NewTabController([]string{"Users", "Roles", "Policies"}),
		users:    ui.NewTableView(userCols, nil, func(u awsiam.IAMUser) string { return "user:" + u.Name }),
		roles:    ui.NewTableView(roleCols, nil, func(r awsiam.IAMRole) string { return "role:" + r.Name }),
		policies: ui.NewTableView(policyCols, nil, func(p awsiam.IAMPolicy) string { return p.ARN }),
	}
}

// fetchTab returns the command that loads the resources for a single tab.
func (lv *ListView) fetchTab(idx int) tea.Cmd {
	client := lv.client
	switch idx {
	case tabUsers:
		return func() tea.Msg {
			users, err := client.ListUsers(context.TODO())
			return usersMsg{users: users, err: err}
		}
	case tabRoles:
		return func() tea.Msg {
			roles, err := client.ListRoles(context.TODO())
			return rolesMsg{roles: roles, err: err}
		}
	case tabPolicies:
		return func() tea.Msg {
			policies, err := client.ListPolicies(context.TODO())
			return policiesMsg{policies: policies, err: err}
		}
	}
	return nil
}

func (lv *ListView) Init() tea.Cmd {
	// Load only the active tab; the rest load on first activation.
	active := lv.tabs.Active()
	lv.loading[active] = true
	return lv.fetchTab(active)
}

func (lv *ListView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// Reserve the tab bar + blank line above the table, and size every
		// tab's table so inactive tabs are windowed too.
		h := max(msg.Height-2, 1)
		lv.users.SetSize(msg.Width, h)
		lv.roles.SetSize(msg.Width, h)
		lv.policies.SetSize(msg.Width, h)
		return lv, nil

	case usersMsg:
		lv.loading[tabUsers] = false
		lv.loaded[tabUsers] = true
		lv.errs[tabUsers] = msg.err
		if msg.err == nil {
			lv.users.SetItems(msg.users)
		}
		return lv, nil

	case rolesMsg:
		lv.loading[tabRoles] = false
		lv.loaded[tabRoles] = true
		lv.errs[tabRoles] = msg.err
		if msg.err == nil {
			lv.roles.SetItems(msg.roles)
		}
		return lv, nil

	case policiesMsg:
		lv.loading[tabPolicies] = false
		lv.loaded[tabPolicies] = true
		lv.errs[tabPolicies] = msg.err
		if msg.err == nil {
			lv.policies.SetItems(msg.policies)
		}
		return lv, nil

	case tea.KeyPressMsg:
		switch msg.String() {
		case "enter":
			active := lv.tabs.Active()
			if !lv.loaded[active] {
				return lv, nil
			}
			id := lv.selectedID()
			if id != "" {
				view := NewDetailView(lv.client, lv.router, id)
				lv.router.Push(view)
				return lv, view.Init()
			}
			return lv, nil
		case "esc", "backspace":
			lv.router.Pop()
			return lv, nil
		case "r":
			// Refresh only the active tab.
			active := lv.tabs.Active()
			lv.loading[active] = true
			return lv, lv.fetchTab(active)
		}
	}

	// Forward to the tab controller, then lazily load a newly-activated tab.
	prev := lv.tabs.Active()
	var cmd tea.Cmd
	lv.tabs, cmd = lv.tabs.Update(msg)
	active := lv.tabs.Active()

	var loadCmd tea.Cmd
	if active != prev && !lv.loaded[active] && !lv.loading[active] {
		lv.loading[active] = true
		loadCmd = lv.fetchTab(active)
	}

	// Forward to the active table.
	var tableCmd tea.Cmd
	switch active {
	case tabUsers:
		lv.users, tableCmd = lv.users.Update(msg)
	case tabRoles:
		lv.roles, tableCmd = lv.roles.Update(msg)
	case tabPolicies:
		lv.policies, tableCmd = lv.policies.Update(msg)
	}

	return lv, tea.Batch(cmd, tableCmd, loadCmd)
}

func (lv *ListView) selectedID() string {
	switch lv.tabs.Active() {
	case 0:
		return lv.users.SelectedID()
	case 1:
		return lv.roles.SelectedID()
	case 2:
		return lv.policies.SelectedID()
	}
	return ""
}

func (lv *ListView) View() tea.View {
	active := lv.tabs.Active()

	var b strings.Builder
	b.WriteString(lv.tabs.View())
	b.WriteString("\n\n")

	switch {
	case lv.loading[active] && !lv.loaded[active]:
		skel := ui.NewSkeleton(80, 6)
		b.WriteString(skel.View())
	case lv.errs[active] != nil:
		b.WriteString("Error: " + lv.errs[active].Error())
	case active == tabUsers:
		b.WriteString(lv.users.View())
	case active == tabRoles:
		b.WriteString(lv.roles.View())
	case active == tabPolicies:
		b.WriteString(lv.policies.View())
	}

	return tea.NewView(b.String())
}

func (lv *ListView) Title() string { return "IAM" }

func (lv *ListView) KeyHints() []plugin.KeyHint {
	return []plugin.KeyHint{
		{Key: "enter", Desc: "view details"},
		{Key: "r", Desc: "refresh"},
		{Key: "/", Desc: "filter"},
		{Key: "s", Desc: "sort"},
		{Key: "[/]", Desc: "switch tab"},
	}
}
