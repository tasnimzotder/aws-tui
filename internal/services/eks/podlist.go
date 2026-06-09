package eks

import (
	"context"

	tea "charm.land/bubbletea/v2"

	awseks "tasnim.dev/aws-tui/internal/aws/eks"
	"tasnim.dev/aws-tui/internal/plugin"
	"tasnim.dev/aws-tui/internal/ui"
)

// PodLister is the watch-synced pod cache the view reads from.
// *awseks.PodInformer satisfies it.
type PodLister interface {
	Start(context.Context) error
	List() ([]awseks.PodInfo, error)
	Stop()
}

type podsMsg struct {
	pods []awseks.PodInfo
	err  error
}

// PodListView displays a cluster's pods from a watch-synced informer cache, so
// listing never re-hits the API server.
type PodListView struct {
	lister  PodLister
	router  plugin.Router
	ctx     context.Context
	cancel  context.CancelFunc
	cluster string
	table   ui.TableView[awseks.PodInfo]
	loading bool
	err     error
}

func podID(p awseks.PodInfo) string { return p.Namespace + "/" + p.Name }

// NewPodListView creates a pod view backed by the given lister. router may be
// nil (esc navigation is then a no-op).
func NewPodListView(lister PodLister, router plugin.Router, clusterName string) *PodListView {
	ctx, cancel := context.WithCancel(context.Background())
	cols := []ui.Column[awseks.PodInfo]{
		{Title: "Namespace", Width: 24, Field: func(p awseks.PodInfo) string { return p.Namespace }},
		{Title: "Name", Width: 40, Field: func(p awseks.PodInfo) string { return p.Name }},
		{Title: "Phase", Width: 12, Field: func(p awseks.PodInfo) string { return p.Phase }},
		{Title: "Node", Width: 30, Field: func(p awseks.PodInfo) string { return p.Node }},
	}
	return &PodListView{
		lister:  lister,
		router:  router,
		ctx:     ctx,
		cancel:  cancel,
		cluster: clusterName,
		table:   ui.NewTableView(cols, nil, podID),
		loading: true,
	}
}

func (v *PodListView) Init() tea.Cmd {
	lister := v.lister
	ctx := v.ctx
	return func() tea.Msg {
		// Start is safe to call repeatedly; it blocks only until the cache is
		// synced, then List reads from memory.
		if err := lister.Start(ctx); err != nil {
			return podsMsg{err: err}
		}
		pods, err := lister.List()
		return podsMsg{pods: pods, err: err}
	}
}

func (v *PodListView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case podsMsg:
		v.loading = false
		if msg.err != nil {
			if v.table.ItemCount() == 0 {
				v.err = msg.err
			}
			return v, nil
		}
		v.err = nil
		v.table.SetItems(msg.pods)
		return v, nil

	case tea.KeyPressMsg:
		if v.loading {
			return v, nil
		}
		switch msg.String() {
		case "esc", "backspace":
			if v.router != nil {
				v.router.Pop()
			}
			return v, nil
		case "r":
			return v, v.Init()
		}
	}

	var cmd tea.Cmd
	v.table, cmd = v.table.Update(msg)
	return v, cmd
}

func (v *PodListView) View() tea.View {
	if v.loading {
		return tea.NewView(ui.NewSkeleton(80, 6).View())
	}
	if v.err != nil {
		return tea.NewView("Error: " + v.err.Error())
	}
	return tea.NewView(v.table.View())
}

func (v *PodListView) Title() string { return "Pods · " + v.cluster }

func (v *PodListView) KeyHints() []plugin.KeyHint {
	return []plugin.KeyHint{
		{Key: "r", Desc: "refresh"},
		{Key: "/", Desc: "filter"},
		{Key: "s", Desc: "sort"},
		{Key: "esc", Desc: "back"},
	}
}

// Close stops the informer's watch and releases its goroutines. Called by the
// router when this view is popped.
func (v *PodListView) Close() {
	v.lister.Stop()
	v.cancel()
}
