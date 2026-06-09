package eks

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	awseks "tasnim.dev/aws-tui/internal/aws/eks"
	"tasnim.dev/aws-tui/internal/plugin"
)

// recordingRouter captures pushed views for navigation tests.
type recordingRouter struct{ pushed []plugin.View }

func (r *recordingRouter) Push(v plugin.View)            { r.pushed = append(r.pushed, v) }
func (r *recordingRouter) Pop()                          {}
func (r *recordingRouter) Navigate(string)              {}
func (r *recordingRouter) NavigateDetail(string, string) {}
func (r *recordingRouter) Toast(plugin.ToastLevel, string) {}

// When a cluster's pods are prepared, the list view pushes a PodListView.
func TestClusterList_PodsOpenPushesPodView(t *testing.T) {
	rr := &recordingRouter{}
	lv := NewListView(nil, rr, "r", "p", nil, aws.Config{})

	var m tea.Model = lv
	m, cmd := m.Update(podsOpenMsg{lister: &fakeLister{}, cluster: "my-cluster"})

	require.Len(t, rr.pushed, 1)
	_, ok := rr.pushed[0].(*PodListView)
	assert.True(t, ok, "should push a PodListView")
	assert.NotNil(t, cmd, "should return the view's Init command")
}

type fakeLister struct {
	pods             []awseks.PodInfo
	startErr         error
	started, stopped int
}

func (f *fakeLister) Start(context.Context) error      { f.started++; return f.startErr }
func (f *fakeLister) List() ([]awseks.PodInfo, error)  { return f.pods, nil }
func (f *fakeLister) Stop()                            { f.stopped++ }

func TestPodListView_LoadsAndRendersPods(t *testing.T) {
	fake := &fakeLister{pods: []awseks.PodInfo{
		{Namespace: "default", Name: "web-1", Phase: "Running", Node: "node-a"},
		{Namespace: "kube-system", Name: "coredns", Phase: "Running", Node: "node-b"},
	}}
	v := NewPodListView(fake, nil, "my-cluster")

	var m tea.Model = v
	m, _ = m.Update(v.Init()()) // run the start+list command

	view := m.(*PodListView).View().Content
	assert.Contains(t, view, "web-1")
	assert.Contains(t, view, "coredns")
	assert.Equal(t, 1, fake.started, "informer started once on init")
}

func TestPodListView_CloseStopsInformer(t *testing.T) {
	fake := &fakeLister{}
	v := NewPodListView(fake, nil, "c")
	v.Close()
	assert.Equal(t, 1, fake.stopped, "Close must stop the informer")
}

func TestPodListView_StartErrorIsShown(t *testing.T) {
	fake := &fakeLister{startErr: errors.New("unauthorized")}
	v := NewPodListView(fake, nil, "c")
	var m tea.Model = v
	m, _ = m.Update(v.Init()())
	assert.Contains(t, m.(*PodListView).View().Content, "unauthorized")
}
