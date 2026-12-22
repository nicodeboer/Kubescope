package kube

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	authv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/metadata/metadatainformer"
	"k8s.io/client-go/tools/cache"

	"kubescope/internal/i18n"
)

const resync = 10 * time.Minute

// syncTimeout bounds the first load; a variable so tests can shorten it.
var syncTimeout = 30 * time.Second

var secretsGVR = schema.GroupVersionResource{Version: "v1", Resource: "secrets"}

// watchedKind is a kind Kubescope reads, with the resource RBAC knows it by.
type watchedKind struct {
	kind, group, resource string
	informer              func(*view) cache.SharedIndexInformer
}

var namespaceKind = watchedKind{kind: "Namespace", resource: "namespaces"}

var watchedKinds = []watchedKind{
	{"Deployment", "apps", "deployments", func(v *view) cache.SharedIndexInformer { return v.factory.Apps().V1().Deployments().Informer() }},
	{"ReplicaSet", "apps", "replicasets", func(v *view) cache.SharedIndexInformer { return v.factory.Apps().V1().ReplicaSets().Informer() }},
	{"StatefulSet", "apps", "statefulsets", func(v *view) cache.SharedIndexInformer { return v.factory.Apps().V1().StatefulSets().Informer() }},
	{"DaemonSet", "apps", "daemonsets", func(v *view) cache.SharedIndexInformer { return v.factory.Apps().V1().DaemonSets().Informer() }},
	{"Pod", "", "pods", func(v *view) cache.SharedIndexInformer { return v.factory.Core().V1().Pods().Informer() }},
	{"Service", "", "services", func(v *view) cache.SharedIndexInformer { return v.factory.Core().V1().Services().Informer() }},
	{"Ingress", "networking.k8s.io", "ingresses", func(v *view) cache.SharedIndexInformer { return v.factory.Networking().V1().Ingresses().Informer() }},
	{"ConfigMap", "", "configmaps", func(v *view) cache.SharedIndexInformer { return v.factory.Core().V1().ConfigMaps().Informer() }},
	{"PersistentVolumeClaim", "", "persistentvolumeclaims", func(v *view) cache.SharedIndexInformer {
		return v.factory.Core().V1().PersistentVolumeClaims().Informer()
	}},
	{"ServiceAccount", "", "serviceaccounts", func(v *view) cache.SharedIndexInformer { return v.factory.Core().V1().ServiceAccounts().Informer() }},
	// Metadata only: Kubescope never downloads secret values.
	{"Secret", "", "secrets", func(v *view) cache.SharedIndexInformer { return v.meta.ForResource(secretsGVR).Informer() }},
}

// view is a synced set of informers for one namespace or the whole cluster.
type view struct {
	factory informers.SharedInformerFactory
	meta    metadatainformer.SharedInformerFactory
	cancel  context.CancelFunc
	// denied holds the kinds the user may not read; they are not watched.
	denied map[string]bool
}

func (v *view) shutdown() {
	v.cancel()
	v.factory.Shutdown()
	v.meta.Shutdown()
}

// view returns the informers that cover a namespace, starting them on first
// use. A failed attempt is not remembered, so opening the namespace again
// retries (for example after activating a role).
func (c *Cluster) view(namespace string) (*view, error) {
	c.viewMu.Lock()
	defer c.viewMu.Unlock()
	if c.stopped {
		return nil, i18n.Errorf("connection closed")
	}
	if c.all != nil {
		return c.all, nil
	}
	if namespace == "" {
		return nil, i18n.Errorf("no namespace selected")
	}
	if v, ok := c.perNS[namespace]; ok {
		return v, nil
	}
	denied, err := deniedKinds(c.ctx, c.client, namespace, watchedKinds)
	if err != nil {
		return nil, err
	}
	if len(denied) == len(watchedKinds) {
		return nil, i18n.Errorf("you have no read rights in namespace %q of context %q (or it does not exist)", namespace, c.Context)
	}
	v, err := c.newView(namespace, denied)
	if err != nil {
		return nil, fmt.Errorf("namespace %q: %w", namespace, err)
	}
	c.perNS[namespace] = v
	return v, nil
}

// newView starts informers for every kind that is not denied and waits for
// the first sync.
func (c *Cluster) newView(namespace string, denied map[string]bool) (*view, error) {
	ctx, cancel := context.WithCancel(c.ctx)
	v := &view{
		factory: informers.NewSharedInformerFactoryWithOptions(c.client, resync, informers.WithNamespace(namespace)),
		meta:    metadatainformer.NewFilteredSharedInformerFactory(c.metadata, resync, namespace, nil),
		cancel:  cancel,
		denied:  denied,
	}
	infs := map[string]cache.SharedIndexInformer{}
	for _, k := range watchedKinds {
		if !denied[k.kind] {
			infs[k.kind] = k.informer(v)
		}
	}
	if err := startAndSync(ctx, infs, c.changed, func() {
		v.factory.Start(ctx.Done())
		v.meta.Start(ctx.Done())
	}); err != nil {
		v.shutdown()
		return nil, err
	}
	return v, nil
}

// startAndSync starts informers and waits for their first sync. When that
// takes too long, the error names the kinds that did not load and why.
func startAndSync(ctx context.Context, infs map[string]cache.SharedIndexInformer, changed, start func()) error {
	var mu sync.Mutex
	lastErr := map[string]error{}
	syncs := make([]cache.InformerSynced, 0, len(infs))
	for kind, inf := range infs {
		if err := inf.SetWatchErrorHandler(func(_ *cache.Reflector, err error) {
			mu.Lock()
			defer mu.Unlock()
			lastErr[kind] = err
		}); err != nil {
			return err
		}
		if changed != nil {
			if _, err := inf.AddEventHandler(cache.ResourceEventHandlerFuncs{
				AddFunc:    func(any) { changed() },
				UpdateFunc: func(any, any) { changed() },
				DeleteFunc: func(any) { changed() },
			}); err != nil {
				return err
			}
		}
		syncs = append(syncs, inf.HasSynced)
	}
	start()

	syncCtx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()
	if cache.WaitForCacheSync(syncCtx.Done(), syncs...) {
		return nil
	}
	if ctx.Err() != nil {
		return i18n.Errorf("connection closed")
	}
	mu.Lock()
	defer mu.Unlock()
	var waiting []string
	for kind, inf := range infs {
		if inf.HasSynced() {
			continue
		}
		if err := lastErr[kind]; err != nil {
			waiting = append(waiting, fmt.Sprintf("%s: %v", kind, err))
		} else {
			waiting = append(waiting, kind+": "+i18n.T("no complete answer yet (slow connection or a large cluster?)"))
		}
	}
	sort.Strings(waiting)
	return i18n.Errorf("not loaded within %s:\n%s", syncTimeout, strings.Join(waiting, "\n"))
}

// deniedKinds asks the API server which kinds the user may not list or watch
// in a namespace ("" = cluster-wide). Same check as `kubectl auth can-i`.
func deniedKinds(ctx context.Context, client kubernetes.Interface, namespace string, kinds []watchedKind) (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		denied   = map[string]bool{}
		firstErr error
	)
	for _, k := range kinds {
		for _, verb := range []string{"list", "watch"} {
			wg.Go(func() {
				r, err := client.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, &authv1.SelfSubjectAccessReview{
					Spec: authv1.SelfSubjectAccessReviewSpec{ResourceAttributes: &authv1.ResourceAttributes{
						Namespace: namespace, Verb: verb, Group: k.group, Resource: k.resource,
					}},
				}, metav1.CreateOptions{})
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err != nil:
					if firstErr == nil {
						firstErr = i18n.Errorf("cannot check your rights: %w", err)
					}
				case !r.Status.Allowed:
					denied[k.kind] = true
				}
			})
		}
	}
	wg.Wait()
	return denied, firstErr
}
