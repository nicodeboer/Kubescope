// Package kube talks to the cluster: kubeconfig contexts, informers and
// read-only lookups. Everything here uses the user's own kubeconfig and
// RBAC; Kubescope stores no credentials of its own.
package kube

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/clientcmd"

	"kubescope/internal/graph"
	"kubescope/internal/i18n"
)

// ContextInfo describes one kubeconfig context.
type ContextInfo struct {
	Name      string `json:"name"`
	Cluster   string `json:"cluster"`
	Namespace string `json:"namespace"`
	Current   bool   `json:"current"`
}

// Contexts lists the contexts of the kubeconfig (KUBECONFIG or ~/.kube/config).
func Contexts() ([]ContextInfo, error) {
	cfg, err := clientcmd.NewDefaultClientConfigLoadingRules().Load()
	if err != nil {
		return nil, err
	}
	out := make([]ContextInfo, 0, len(cfg.Contexts))
	for name, c := range cfg.Contexts {
		out = append(out, ContextInfo{Name: name, Cluster: c.Cluster, Namespace: c.Namespace, Current: name == cfg.CurrentContext})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func restConfig(contextName string) (*rest.Config, error) {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	overrides := &clientcmd.ConfigOverrides{CurrentContext: contextName}
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides).ClientConfig()
	if err != nil {
		return nil, err
	}
	cfg.UserAgent = "kubescope"
	return cfg, nil
}

// Cluster is a live connection to one context, backed by informers so the
// UI reads from a local cache and gets change notifications for free.
//
// With enough rights one view watches the whole cluster. Otherwise every
// namespace gets its own view, started when it is first opened, holding only
// the kinds the user may read there.
type Cluster struct {
	Context  string
	client   kubernetes.Interface
	metadata metadata.Interface
	dynamic  dynamic.Interface
	plans    planStore
	ctx      context.Context
	cancel   context.CancelFunc
	onChange func()

	// namespaces watches the namespace list. Users who may list but not watch
	// namespaces get namespaceList instead, read once when connecting. Both
	// are nil when listing is not allowed.
	namespaces    informers.SharedInformerFactory
	namespaceList []string

	viewMu  sync.Mutex
	all     *view // set when the whole cluster may be watched
	perNS   map[string]*view
	stopped bool

	changedMu sync.Mutex
	timer     *time.Timer
}

// Connect opens a context, finds out what the user may read and waits for
// the first sync of what can be watched cluster-wide. onChange is called
// (debounced) whenever a watched object changes.
func Connect(ctx context.Context, contextName string, onChange func()) (*Cluster, error) {
	cfg, err := restConfig(contextName)
	if err != nil {
		return nil, err
	}
	// The default (5 per second) would make the access checks slow.
	cfg.QPS, cfg.Burst = 50, 100
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	metaClient, err := metadata.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	// Fail fast with a clear message instead of waiting on informers.
	if _, err := client.Discovery().ServerVersion(); err != nil {
		return nil, i18n.Errorf("cannot reach cluster of context %q: %w", contextName, err)
	}
	return connect(ctx, contextName, client, metaClient, dyn, onChange)
}

func connect(ctx context.Context, contextName string, client kubernetes.Interface, metaClient metadata.Interface, dyn dynamic.Interface, onChange func()) (*Cluster, error) {
	ctx, cancel := context.WithCancel(ctx)
	c := &Cluster{
		Context:  contextName,
		client:   client,
		metadata: metaClient,
		dynamic:  dyn,
		ctx:      ctx,
		cancel:   cancel,
		onChange: onChange,
		perNS:    map[string]*view{},
	}
	denied, err := deniedKinds(ctx, client, metav1.NamespaceAll, append([]watchedKind{namespaceKind}, watchedKinds...))
	if err != nil {
		cancel()
		return nil, err
	}
	if !denied[namespaceKind.kind] {
		f := informers.NewSharedInformerFactory(client, resync)
		inf := f.Core().V1().Namespaces().Informer()
		if err := startAndSync(ctx, map[string]cache.SharedIndexInformer{namespaceKind.kind: inf}, nil,
			func() { f.Start(ctx.Done()) }); err != nil {
			cancel()
			return nil, fmt.Errorf("context %q: %w", contextName, err)
		}
		c.namespaces = f
	} else {
		// Just try it: an error means the user has to type a namespace.
		c.namespaceList = listNamespaces(ctx, client)
	}
	delete(denied, namespaceKind.kind)
	if len(denied) == 0 {
		if c.all, err = c.newView(metav1.NamespaceAll, denied); err != nil {
			c.Close()
			return nil, fmt.Errorf("context %q: %w", contextName, err)
		}
	}
	return c, nil
}

// listNamespaces returns the sorted namespace names, or nil if they cannot
// be listed.
func listNamespaces(ctx context.Context, client kubernetes.Interface) []string {
	ctx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()
	list, err := client.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(list.Items))
	for _, n := range list.Items {
		out = append(out, n.Name)
	}
	sort.Strings(out)
	return out
}

// changed coalesces bursts of events (a rollout produces dozens) into one
// UI refresh.
func (c *Cluster) changed() {
	if c.onChange == nil {
		return
	}
	c.changedMu.Lock()
	defer c.changedMu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
	}
	c.timer = time.AfterFunc(250*time.Millisecond, c.onChange)
}

// Close stops all informers.
func (c *Cluster) Close() {
	c.cancel() // first: it also ends a view that is still syncing
	c.viewMu.Lock()
	defer c.viewMu.Unlock()
	c.stopped = true
	if c.namespaces != nil {
		c.namespaces.Shutdown()
	}
	if c.all != nil {
		c.all.shutdown()
	}
	for _, v := range c.perNS {
		v.shutdown()
	}
}

// ClusterWide reports whether everything is watched in the whole cluster.
func (c *Cluster) ClusterWide() bool { return c.all != nil }

// CanListNamespaces reports whether Namespaces can return anything.
func (c *Cluster) CanListNamespaces() bool { return c.namespaces != nil || c.namespaceList != nil }

// Namespaces returns the namespace names, sorted. It is empty (not nil) when
// the user may not list them.
func (c *Cluster) Namespaces() ([]string, error) {
	if c.namespaces == nil {
		return append([]string{}, c.namespaceList...), nil
	}
	list, err := c.namespaces.Core().V1().Namespaces().Lister().List(labels.Everything())
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(list))
	for _, n := range list {
		out = append(out, n.Name)
	}
	sort.Strings(out)
	return out, nil
}

// Graph builds the relationship graph for a namespace from the cache.
func (c *Cluster) Graph(namespace string) (graph.Graph, error) {
	v, err := c.view(namespace)
	if err != nil {
		return graph.Graph{}, err
	}
	in := graph.Input{Namespace: namespace, Unreadable: v.denied}
	everything := labels.Everything()
	f := v.factory
	// Never touch the lister of a kind that is not watched: it would only
	// return an empty list, which is not the same as "there are none".
	read := func(kind string, list func() error) {
		if err == nil && !v.denied[kind] {
			err = list()
		}
	}
	read("Deployment", func() (e error) {
		in.Deployments, e = f.Apps().V1().Deployments().Lister().Deployments(namespace).List(everything)
		return
	})
	read("ReplicaSet", func() (e error) {
		in.ReplicaSets, e = f.Apps().V1().ReplicaSets().Lister().ReplicaSets(namespace).List(everything)
		return
	})
	read("StatefulSet", func() (e error) {
		in.StatefulSets, e = f.Apps().V1().StatefulSets().Lister().StatefulSets(namespace).List(everything)
		return
	})
	read("DaemonSet", func() (e error) {
		in.DaemonSets, e = f.Apps().V1().DaemonSets().Lister().DaemonSets(namespace).List(everything)
		return
	})
	read("Pod", func() (e error) {
		in.Pods, e = f.Core().V1().Pods().Lister().Pods(namespace).List(everything)
		return
	})
	read("Service", func() (e error) {
		in.Services, e = f.Core().V1().Services().Lister().Services(namespace).List(everything)
		return
	})
	read("Ingress", func() (e error) {
		in.Ingresses, e = f.Networking().V1().Ingresses().Lister().Ingresses(namespace).List(everything)
		return
	})
	read("ConfigMap", func() (e error) {
		in.ConfigMaps, e = f.Core().V1().ConfigMaps().Lister().ConfigMaps(namespace).List(everything)
		return
	})
	read("PersistentVolumeClaim", func() (e error) {
		in.PVCs, e = f.Core().V1().PersistentVolumeClaims().Lister().PersistentVolumeClaims(namespace).List(everything)
		return
	})
	read("ServiceAccount", func() (e error) {
		in.ServiceAccounts, e = f.Core().V1().ServiceAccounts().Lister().ServiceAccounts(namespace).List(everything)
		return
	})
	read("Secret", func() error {
		secrets, e := v.meta.ForResource(secretsGVR).Lister().ByNamespace(namespace).List(everything)
		for _, s := range secrets {
			if m, ok := s.(*metav1.PartialObjectMetadata); ok {
				in.Secrets = append(in.Secrets, m)
			}
		}
		return e
	})
	if err != nil {
		return graph.Graph{}, err
	}
	return graph.Build(in), nil
}

// Event is a trimmed-down Kubernetes event for the details panel.
type Event struct {
	Type    string `json:"type"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
	Count   int32  `json:"count"`
	Age     string `json:"age"`
}

// Events returns the events that concern one object, newest first.
func (c *Cluster) Events(ctx context.Context, namespace, kind, name string) ([]Event, error) {
	list, err := c.client.CoreV1().Events(namespace).List(ctx, metav1.ListOptions{
		FieldSelector: fmt.Sprintf("involvedObject.kind=%s,involvedObject.name=%s", kind, name),
	})
	if err != nil {
		return nil, err
	}
	items := list.Items
	sort.Slice(items, func(i, j int) bool { return lastSeen(items[i]).After(lastSeen(items[j])) })
	out := make([]Event, 0, len(items))
	for _, e := range items {
		count := e.Count
		if count == 0 {
			count = 1
		}
		out = append(out, Event{Type: e.Type, Reason: e.Reason, Message: e.Message, Count: count,
			Age: time.Since(lastSeen(e)).Round(time.Second).String()})
	}
	return out, nil
}

func lastSeen(e corev1.Event) time.Time {
	switch {
	case !e.LastTimestamp.IsZero():
		return e.LastTimestamp.Time
	case !e.EventTime.IsZero():
		return e.EventTime.Time
	default:
		return e.CreationTimestamp.Time
	}
}
