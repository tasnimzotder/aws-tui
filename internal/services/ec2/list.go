package ec2

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	awsec2 "tasnim.dev/aws-tui/internal/aws/ec2"
	"tasnim.dev/aws-tui/internal/cache"
	"tasnim.dev/aws-tui/internal/plugin"
	"tasnim.dev/aws-tui/internal/ui"
)

// cacheTTL is how long cached EC2 instances are considered fresh.
const cacheTTL = 300

func instanceID(i awsec2.EC2Instance) string   { return i.InstanceID }
func instanceName(i awsec2.EC2Instance) string { return i.Name }

// instancesPageMsg carries one page of instances plus the token for the next.
type instancesPageMsg struct {
	instances []awsec2.EC2Instance
	next      *string
	err       error
}

// ListView displays EC2 instances in a table.
type ListView struct {
	client      EC2Client
	router      plugin.Router
	cache       *cache.DB
	table       ui.TableView[awsec2.EC2Instance]
	instances   []awsec2.EC2Instance // accumulated across streamed pages
	loadedPages int
	loading     bool
	err         error
	region      string
	profile     string
}

// NewListView creates a new EC2 ListView. cacheDB may be nil to disable caching.
func NewListView(client EC2Client, router plugin.Router, region, profile string, cacheDB *cache.DB) *ListView {
	cols := ec2Columns()
	tv := ui.NewTableView(cols, nil, instanceID)
	return &ListView{
		client:  client,
		router:  router,
		cache:   cacheDB,
		table:   tv,
		loading: true,
		region:  region,
		profile: profile,
	}
}

func ec2Columns() []ui.Column[awsec2.EC2Instance] {
	return []ui.Column[awsec2.EC2Instance]{
		{Title: "State", Width: 3, Field: func(i awsec2.EC2Instance) string {
			return stateDot(i.State)
		}},
		{Title: "Name", Width: 24, Field: func(i awsec2.EC2Instance) string { return i.Name }},
		{Title: "Instance ID", Width: 20, Field: func(i awsec2.EC2Instance) string { return i.InstanceID }},
		{Title: "Type", Width: 14, Field: func(i awsec2.EC2Instance) string { return i.Type }},
		{Title: "AZ", Width: 14, Field: func(i awsec2.EC2Instance) string { return i.AZ }},
		{Title: "Private IP", Width: 16, Field: func(i awsec2.EC2Instance) string { return i.PrivateIP }},
		{Title: "Public IP", Width: 16, Field: func(i awsec2.EC2Instance) string { return i.PublicIP }},
	}
}

var (
	greenDot  = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Render("●")
	yellowDot = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render("●")
	redDot    = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Render("●")
	grayDot   = lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render("●")
)

func stateDot(state string) string {
	switch state {
	case "running":
		return greenDot
	case "pending", "stopping":
		return yellowDot
	case "stopped", "terminated", "shutting-down":
		return redDot
	default:
		return grayDot
	}
}

// fetchPage loads a single page of instances; passing a nil token fetches the
// first page.
func (lv *ListView) fetchPage(token *string) tea.Cmd {
	client := lv.client
	return func() tea.Msg {
		instances, _, next, err := client.ListInstancesPage(context.TODO(), token)
		return instancesPageMsg{instances: instances, next: next, err: err}
	}
}

func (lv *ListView) Init() tea.Cmd {
	lv.instances = nil
	lv.err = nil
	lv.loadedPages = 0
	lv.loading = true
	// Paint cached instances instantly, then revalidate from the API.
	lv.loadFromCache()
	return lv.fetchPage(nil)
}

// loadFromCache populates the table from cached instances if any are present,
// clearing the loading state so stale data shows while revalidation runs.
func (lv *ListView) loadFromCache() {
	if lv.cache == nil {
		return
	}
	res, err := lv.cache.GetResources(context.TODO(), "ec2", lv.region, lv.profile)
	if err != nil || len(res) == 0 {
		return
	}
	items, err := cache.Decode[awsec2.EC2Instance](res)
	if err != nil {
		return
	}
	lv.instances = items
	lv.table.SetItems(items)
	lv.loading = false
}

// saveToCache writes the currently loaded instances to the cache.
func (lv *ListView) saveToCache() {
	if lv.cache == nil {
		return
	}
	res, err := cache.Encode(lv.instances, instanceID, instanceName)
	if err != nil {
		return
	}
	_ = lv.cache.ReplaceResources(context.TODO(), "ec2", lv.region, lv.profile, res, cacheTTL)
}

func (lv *ListView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case instancesPageMsg:
		lv.loading = false
		if msg.err != nil {
			// Keep showing stale cached data on a revalidation failure; only
			// surface the error when there is nothing to display.
			if len(lv.instances) == 0 {
				lv.err = msg.err
			}
			return lv, nil
		}
		// The first fresh page replaces any cached data; later pages append.
		if lv.loadedPages == 0 {
			lv.instances = msg.instances
		} else {
			lv.instances = append(lv.instances, msg.instances...)
		}
		lv.loadedPages++
		lv.table.SetItems(lv.instances)
		if msg.next != nil {
			return lv, lv.fetchPage(msg.next)
		}
		// Last page: persist the full result set.
		lv.saveToCache()
		return lv, nil

	case tea.KeyPressMsg:
		if lv.loading {
			return lv, nil
		}

		switch msg.String() {
		case "enter":
			if id := lv.table.SelectedID(); id != "" {
				view := NewDetailView(lv.client, lv.router, id, lv.region, lv.profile)
				lv.router.Push(view)
				return lv, view.Init()
			}
			return lv, nil
		case "esc", "backspace":
			lv.router.Pop()
			return lv, nil
		case "r":
			return lv, lv.Init()
		}
	}

	var cmd tea.Cmd
	lv.table, cmd = lv.table.Update(msg)
	return lv, cmd
}

func (lv *ListView) View() tea.View {
	if lv.loading {
		skel := ui.NewSkeleton(80, 6)
		return tea.NewView(skel.View())
	}
	if lv.err != nil {
		return tea.NewView("Error: " + lv.err.Error())
	}
	return tea.NewView(lv.table.View())
}

func (lv *ListView) Title() string { return "EC2 Instances" }

func (lv *ListView) KeyHints() []plugin.KeyHint {
	return []plugin.KeyHint{
		{Key: "enter", Desc: "view details"},
		{Key: "r", Desc: "refresh"},
		{Key: "/", Desc: "filter"},
		{Key: "s", Desc: "sort"},
	}
}
