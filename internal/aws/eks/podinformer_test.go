package eks

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func testPod(ns, name, phase, node string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
		Spec:       corev1.PodSpec{NodeName: node},
		Status:     corev1.PodStatus{Phase: corev1.PodPhase(phase)},
	}
}

// The informer should serve pods from a watch-synced local cache rather than
// hitting the API on every list (the k9s model for large clusters).
func TestPodInformer_ListsFromCache(t *testing.T) {
	client := fake.NewSimpleClientset(
		testPod("default", "web-1", "Running", "node-a"),
		testPod("default", "web-2", "Pending", "node-b"),
	)
	pi := NewPodInformer(client, "default")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, pi.Start(ctx))
	defer pi.Stop()

	pods, err := pi.List()
	require.NoError(t, err)
	assert.Len(t, pods, 2)
}

// Start is called again on every refresh, so it must be safe to call more than
// once (no panic, no duplicate watch).
func TestPodInformer_StartIsIdempotent(t *testing.T) {
	client := fake.NewSimpleClientset(testPod("default", "web-1", "Running", "node-a"))
	pi := NewPodInformer(client, "default")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	require.NoError(t, pi.Start(ctx))
	require.NoError(t, pi.Start(ctx)) // second call must not panic
	defer pi.Stop()

	pods, err := pi.List()
	require.NoError(t, err)
	assert.Len(t, pods, 1)
}

// New pods appearing in the cluster must show up in the cache via the watch,
// without an explicit re-list.
func TestPodInformer_ReflectsWatchUpdates(t *testing.T) {
	client := fake.NewSimpleClientset(testPod("default", "web-1", "Running", "node-a"))
	pi := NewPodInformer(client, "default")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, pi.Start(ctx))
	defer pi.Stop()

	_, err := client.CoreV1().Pods("default").Create(ctx, testPod("default", "web-2", "Running", "node-b"), metav1.CreateOptions{})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		pods, _ := pi.List()
		return len(pods) == 2
	}, 2*time.Second, 10*time.Millisecond, "informer cache should pick up the new pod via watch")
}
