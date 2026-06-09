package eks

import (
	"context"
	"fmt"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	listersv1 "k8s.io/client-go/listers/core/v1"
	k8scache "k8s.io/client-go/tools/cache"
)

// PodInfo is a minimal, UI-facing view of a Kubernetes pod.
type PodInfo struct {
	Name      string
	Namespace string
	Phase     string
	Node      string
}

// PodInformer maintains a watch-synced local cache of pods for a namespace,
// so listing reads from memory instead of hitting the API server on every
// refresh. This is the k9s model that keeps large clusters responsive.
type PodInformer struct {
	namespace string
	factory   informers.SharedInformerFactory
	lister    listersv1.PodLister
	synced    k8scache.InformerSynced

	stop      chan struct{}
	stopOnce  sync.Once
	startOnce sync.Once
}

// NewPodInformerForCluster builds a pod informer for an EKS cluster by deriving
// a Kubernetes client from the cluster's endpoint/CA and a SigV4 token
// provider. Pass namespace "" to watch all namespaces. Construction is
// network-free; the watch only opens when Start is called.
func NewPodInformerForCluster(cfg aws.Config, cluster EKSCluster, namespace string) (*PodInformer, error) {
	tp := NewTokenProvider(cfg, cluster.Name)
	k8s, err := NewK8sClient(cluster.Endpoint, cluster.CertAuthority, tp)
	if err != nil {
		return nil, err
	}
	return k8s.PodInformer(namespace), nil
}

// NewPodInformer creates a pod informer for the given namespace. Pass a
// namespace of "" to watch all namespaces.
func NewPodInformer(client kubernetes.Interface, namespace string) *PodInformer {
	factory := informers.NewSharedInformerFactoryWithOptions(client, 0, informers.WithNamespace(namespace))
	pods := factory.Core().V1().Pods()
	return &PodInformer{
		namespace: namespace,
		factory:   factory,
		lister:    pods.Lister(),
		synced:    pods.Informer().HasSynced,
		stop:      make(chan struct{}),
	}
}

// Start begins the watch and blocks until the cache has performed its initial
// sync. It is safe to call repeatedly (e.g. on each refresh): the watch and its
// context-cancellation goroutine are started only once, while later calls just
// re-confirm the cache is synced. The informer is stopped when ctx is cancelled
// or Stop is called.
func (p *PodInformer) Start(ctx context.Context) error {
	p.startOnce.Do(func() {
		go func() {
			<-ctx.Done()
			p.Stop()
		}()
		p.factory.Start(p.stop)
	})
	if !k8scache.WaitForCacheSync(p.stop, p.synced) {
		return fmt.Errorf("eks: pod informer cache failed to sync")
	}
	return nil
}

// List returns the pods currently in the cache. It performs no API calls.
func (p *PodInformer) List() ([]PodInfo, error) {
	pods, err := p.lister.Pods(p.namespace).List(labels.Everything())
	if err != nil {
		return nil, err
	}
	out := make([]PodInfo, 0, len(pods))
	for _, pod := range pods {
		out = append(out, PodInfo{
			Name:      pod.Name,
			Namespace: pod.Namespace,
			Phase:     string(pod.Status.Phase),
			Node:      pod.Spec.NodeName,
		})
	}
	return out, nil
}

// Stop terminates the watch. It is safe to call multiple times.
func (p *PodInformer) Stop() {
	p.stopOnce.Do(func() { close(p.stop) })
}
