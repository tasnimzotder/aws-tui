package s3

import (
	"context"

	tea "charm.land/bubbletea/v2"

	awss3 "tasnim.dev/aws-tui/internal/aws/s3"
	"tasnim.dev/aws-tui/internal/cache"
	"tasnim.dev/aws-tui/internal/plugin"
	"tasnim.dev/aws-tui/internal/ui"
)

// bucketsMsg carries the result of fetching buckets (without regions).
type bucketsMsg struct {
	buckets []awss3.S3Bucket
	err     error
}

// bucketsResolvedMsg carries buckets with their regions filled in.
type bucketsResolvedMsg struct {
	buckets []awss3.S3Bucket
}

// ListView displays S3 buckets in a table.
type ListView struct {
	client  S3Client
	router  plugin.Router
	cache   *cache.Typed[awss3.S3Bucket]
	table   ui.TableView[awss3.S3Bucket]
	buckets []awss3.S3Bucket
	loading bool
	err     error
}

func bucketName(b awss3.S3Bucket) string { return b.Name }

// NewListView creates a new S3 bucket ListView. cacheDB may be nil.
func NewListView(client S3Client, router plugin.Router, region, profile string, cacheDB *cache.DB) *ListView {
	cols := bucketColumns()
	tv := ui.NewTableView(cols, nil, bucketName)
	return &ListView{
		client:  client,
		router:  router,
		cache:   cache.NewTyped(cacheDB, "s3", region, profile, bucketName, bucketName, 300),
		table:   tv,
		loading: true,
	}
}

func bucketColumns() []ui.Column[awss3.S3Bucket] {
	return []ui.Column[awss3.S3Bucket]{
		{Title: "Name", Width: 40, Field: func(b awss3.S3Bucket) string { return b.Name }},
		{Title: "Region", Width: 16, Field: func(b awss3.S3Bucket) string { return b.Region }},
		{Title: "Created", Width: 20, Field: func(b awss3.S3Bucket) string {
			if b.CreatedAt.IsZero() {
				return ""
			}
			return b.CreatedAt.Format("2006-01-02 15:04")
		}},
	}
}

func (lv *ListView) fetchBuckets() tea.Cmd {
	client := lv.client
	return func() tea.Msg {
		buckets, err := client.ListBuckets(context.TODO())
		return bucketsMsg{buckets: buckets, err: err}
	}
}

// resolveRegions resolves the regions for the given buckets in the background.
// On error it silently keeps the region-less list rather than failing the view.
func (lv *ListView) resolveRegions(buckets []awss3.S3Bucket) tea.Cmd {
	client := lv.client
	return func() tea.Msg {
		resolved, err := client.ResolveBucketRegions(context.TODO(), buckets)
		if err != nil {
			return nil
		}
		return bucketsResolvedMsg{buckets: resolved}
	}
}

func (lv *ListView) Init() tea.Cmd {
	if items, ok := lv.cache.Load(context.TODO()); ok {
		lv.buckets = items
		lv.table.SetItems(items)
		lv.loading = false
	}
	return lv.fetchBuckets()
}

func (lv *ListView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case bucketsMsg:
		lv.loading = false
		if msg.err != nil {
			// Keep showing stale cached buckets on a revalidation failure.
			if lv.table.FilteredCount() == 0 {
				lv.err = msg.err
			}
			return lv, nil
		}
		// Paint immediately, then resolve regions in the background.
		lv.buckets = msg.buckets
		lv.table.SetItems(msg.buckets)
		return lv, lv.resolveRegions(msg.buckets)

	case bucketsResolvedMsg:
		lv.buckets = msg.buckets
		lv.table.SetItems(msg.buckets)
		lv.cache.Save(context.TODO(), msg.buckets)
		return lv, nil

	case tea.KeyPressMsg:
		if lv.loading {
			return lv, nil
		}

		switch msg.String() {
		case "enter":
			selected := lv.table.SelectedItem()
			if selected.Name != "" {
				view := NewDetailView(lv.client, lv.router, selected.Name, selected.Region)
				lv.router.Push(view)
				return lv, view.Init()
			}
			return lv, nil
		case "esc", "backspace":
			lv.router.Pop()
			return lv, nil
		case "r":
			lv.loading = true
			return lv, lv.fetchBuckets()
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

func (lv *ListView) Title() string { return "S3 Buckets" }

func (lv *ListView) KeyHints() []plugin.KeyHint {
	return []plugin.KeyHint{
		{Key: "enter", Desc: "browse bucket"},
		{Key: "r", Desc: "refresh"},
		{Key: "/", Desc: "filter"},
		{Key: "s", Desc: "sort"},
	}
}
