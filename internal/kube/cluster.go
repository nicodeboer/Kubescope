// Package kube talks to the cluster: kubeconfig contexts, informers and
// read-only lookups. Everything here uses the user's own kubeconfig and
// RBAC; Kubescope stores no credentials of its own.
package kube

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/metadata/metadatainformer"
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
type Cluster struct {
	Context string
	client  kubernetes.Interface
	dynamic dynamic.Interface
	plans   planStore
	factory informers.SharedInformerFactory
	meta    metadatainformer.SharedInformerFactory
	cancel  context.CancelFunc

	changedMu sync.Mutex
	timer     *time.Timer
}

var secretsGVR = schema.GroupVersionResource{Version: "v1", Resource: "secrets"}

// syncTimeout bounds the first load of all resources.
var syncTimeout = 30 * time.Second

// Connect starts informers for the given context and waits for the first
// sync. onChange is called (debounced) whenever a watched object changes.
func Connect(ctx context.Context, contextName string, onChange func()) (*Cluster, error) {
	cfg, err := restConfig(contextName)
	if err != nil {
		return nil, err
	}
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

	ctx, cancel := context.WithCancel(ctx)
	c := &Cluster{
		Context: contextName,
		client:  client,
		dynamic: dyn,
		factory: informers.NewSharedInformerFactory(client, 10*time.Minute),
		// Secrets: metadata only. Kubescope never downloads secret values.
		meta:   metadatainformer.NewSharedInformerFactory(metaClient, 10*time.Minute),
		cancel: cancel,
	}

	handler := cache.ResourceEventHandlerFuncs{
		AddFunc:    func(any) { c.changed(onChange) },
		UpdateFunc: func(any, any) { c.changed(onChange) },
		DeleteFunc: func(any) { c.changed(onChange) },
	}
	informers := []struct {
		resource string
		informer cache.SharedIndexInformer
	}{
		{"namespaces", c.factory.Core().V1().Namespaces().Informer()},
		{"deployments", c.factory.Apps().V1().Deployments().Informer()},
		{"replicasets", c.factory.Apps().V1().ReplicaSets().Informer()},
		{"statefulsets", c.factory.Apps().V1().StatefulSets().Informer()},
		{"daemonsets", c.factory.Apps().V1().DaemonSets().Informer()},
		{"pods", c.factory.Core().V1().Pods().Informer()},
		{"services", c.factory.Core().V1().Services().Informer()},
		{"ingresses", c.factory.Networking().V1().Ingresses().Informer()},
		{"configmaps", c.factory.Core().V1().ConfigMaps().Informer()},
		{"persistentvolumeclaims", c.factory.Core().V1().PersistentVolumeClaims().Informer()},
		{"serviceaccounts", c.factory.Core().V1().ServiceAccounts().Informer()},
		{"secrets", c.meta.ForResource(secretsGVR).Informer()},
	}
	// client-go only logs list/watch errors, which a desktop app never shows:
	// keep the last one per resource to explain a failed connect.
	var errMu sync.Mutex
	lastErr := map[string]error{}
	syncs := make([]cache.InformerSynced, 0, len(informers))
	for _, i := range informers {
		if _, err := i.informer.AddEventHandler(handler); err != nil {
			cancel()
			return nil, err
		}
		if err := i.informer.SetWatchErrorHandler(func(r *cache.Reflector, err error) {
			errMu.Lock()
			lastErr[i.resource] = err
			errMu.Unlock()
			cache.DefaultWatchErrorHandler(ctx, r, err)
		}); err != nil {
			cancel()
			return nil, err
		}
		syncs = append(syncs, i.informer.HasSynced)
	}
	c.factory.Start(ctx.Done())
	c.meta.Start(ctx.Done())

	syncCtx, syncCancel := context.WithTimeout(ctx, syncTimeout)
	defer syncCancel()
	if !cache.WaitForCacheSync(syncCtx.Done(), syncs...) {
		var failed []string
		errMu.Lock()
		for _, i := range informers {
			if i.informer.HasSynced() {
				continue
			}
			reason := i18n.T("still loading (slow connection or very large cluster?)")
			if e := lastErr[i.resource]; e != nil {
				reason = e.Error()
			}
			failed = append(failed, i.resource+": "+reason)
		}
		errMu.Unlock()
		cancel()
		return nil, i18n.Errorf("timed out after %s loading resources from %q:\n%s",
			syncTimeout, contextName, strings.Join(failed, "\n"))
	}
	return c, nil
}

// changed coalesces bursts of events (a rollout produces dozens) into one
// UI refresh.
func (c *Cluster) changed(onChange func()) {
	if onChange == nil {
		return
	}
	c.changedMu.Lock()
	defer c.changedMu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
	}
	c.timer = time.AfterFunc(250*time.Millisecond, onChange)
}

// Close stops all informers.
func (c *Cluster) Close() {
	c.cancel()
	c.factory.Shutdown()
	c.meta.Shutdown()
}

// Namespaces returns the namespace names, sorted.
func (c *Cluster) Namespaces() ([]string, error) {
	list, err := c.factory.Core().V1().Namespaces().Lister().List(labels.Everything())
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
	everything := labels.Everything()
	f := c.factory
	in := graph.Input{Namespace: namespace}
	var err error
	collect := func(e error) {
		if err == nil {
			err = e
		}
	}

	var e error
	in.Deployments, e = f.Apps().V1().Deployments().Lister().Deployments(namespace).List(everything)
	collect(e)
	in.ReplicaSets, e = f.Apps().V1().ReplicaSets().Lister().ReplicaSets(namespace).List(everything)
	collect(e)
	in.StatefulSets, e = f.Apps().V1().StatefulSets().Lister().StatefulSets(namespace).List(everything)
	collect(e)
	in.DaemonSets, e = f.Apps().V1().DaemonSets().Lister().DaemonSets(namespace).List(everything)
	collect(e)
	in.Pods, e = f.Core().V1().Pods().Lister().Pods(namespace).List(everything)
	collect(e)
	in.Services, e = f.Core().V1().Services().Lister().Services(namespace).List(everything)
	collect(e)
	in.Ingresses, e = f.Networking().V1().Ingresses().Lister().Ingresses(namespace).List(everything)
	collect(e)
	in.ConfigMaps, e = f.Core().V1().ConfigMaps().Lister().ConfigMaps(namespace).List(everything)
	collect(e)
	in.PVCs, e = f.Core().V1().PersistentVolumeClaims().Lister().PersistentVolumeClaims(namespace).List(everything)
	collect(e)
	in.ServiceAccounts, e = f.Core().V1().ServiceAccounts().Lister().ServiceAccounts(namespace).List(everything)
	collect(e)

	secrets, e := c.meta.ForResource(secretsGVR).Lister().ByNamespace(namespace).List(everything)
	collect(e)
	for _, s := range secrets {
		if m, ok := s.(*metav1.PartialObjectMetadata); ok {
			in.Secrets = append(in.Secrets, m)
		}
	}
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
