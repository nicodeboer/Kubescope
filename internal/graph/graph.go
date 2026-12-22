// Package graph builds a relationship graph between Kubernetes objects.
//
// It is deliberately free of any client or cluster code: it takes plain
// API objects and returns nodes and edges, each edge carrying a human
// readable "reason" so the UI can explain *why* two objects are related.
package graph

import (
	"fmt"
	"sort"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"

	"kubescope/internal/i18n"
)

// EdgeType classifies how two objects are related.
type EdgeType string

const (
	EdgeOwns     EdgeType = "owns"     // ownerReferences (controller hierarchy)
	EdgeSelects  EdgeType = "selects"  // Service label selector -> Pod
	EdgeRoutes   EdgeType = "routes"   // Ingress rule -> Service
	EdgeMounts   EdgeType = "mounts"   // Pod volume -> ConfigMap/Secret/PVC
	EdgeEnv      EdgeType = "env"      // Pod env/envFrom -> ConfigMap/Secret
	EdgeIdentity EdgeType = "identity" // Pod -> ServiceAccount
)

// Severity of a warning attached to a node.
type Severity string

const (
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// Warning explains something that looks wrong about a node.
type Warning struct {
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	Hint     string   `json:"hint,omitempty"`
}

// Node is one Kubernetes object in the graph.
type Node struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind"`
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Status    string            `json:"status,omitempty"`
	Labels    map[string]string `json:"labels,omitempty"`
	// Missing is true when the object is referenced but does not exist.
	Missing  bool      `json:"missing,omitempty"`
	Warnings []Warning `json:"warnings,omitempty"`
}

// Edge is a directed relationship from Source to Target.
type Edge struct {
	ID     string   `json:"id"`
	Source string   `json:"source"`
	Target string   `json:"target"`
	Type   EdgeType `json:"type"`
	Reason string   `json:"reason"`
}

// Graph is the result handed to the UI.
type Graph struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
	// Unreadable lists the kinds the user has no rights to read here.
	Unreadable []string `json:"unreadable"`
}

// Input holds all objects of one namespace. Secrets are metadata only:
// the graph never needs (and must never see) secret values.
type Input struct {
	Namespace       string
	Deployments     []*appsv1.Deployment
	ReplicaSets     []*appsv1.ReplicaSet
	StatefulSets    []*appsv1.StatefulSet
	DaemonSets      []*appsv1.DaemonSet
	Pods            []*corev1.Pod
	Services        []*corev1.Service
	Ingresses       []*networkingv1.Ingress
	ConfigMaps      []*corev1.ConfigMap
	Secrets         []*metav1.PartialObjectMetadata
	PVCs            []*corev1.PersistentVolumeClaim
	ServiceAccounts []*corev1.ServiceAccount
	// Unreadable holds the kinds that could not be loaded. For those, "not in
	// the input" does not mean "does not exist".
	Unreadable map[string]bool
}

// NodeID returns the stable id used for an object.
func NodeID(kind, namespace, name string) string {
	return kind + "/" + namespace + "/" + name
}

type builder struct {
	ns         string
	nodes      map[string]*Node
	edges      map[string]Edge
	unreadable map[string]bool
}

func (b *builder) add(kind string, meta metav1.Object, status string) *Node {
	id := NodeID(kind, meta.GetNamespace(), meta.GetName())
	n := &Node{
		ID:        id,
		Kind:      kind,
		Name:      meta.GetName(),
		Namespace: meta.GetNamespace(),
		Status:    status,
		Labels:    meta.GetLabels(),
	}
	b.nodes[id] = n
	return n
}

// ref returns the node for a referenced object, creating a "missing"
// placeholder if it does not exist. If the kind cannot be read, nobody knows
// whether it exists, so the placeholder says that instead.
func (b *builder) ref(kind, name string) *Node {
	id := NodeID(kind, b.ns, name)
	if n, ok := b.nodes[id]; ok {
		return n
	}
	if b.unreadable[kind] {
		n := &Node{ID: id, Kind: kind, Name: name, Namespace: b.ns, Status: i18n.T("no read access")}
		b.nodes[id] = n
		return n
	}
	n := &Node{
		ID: id, Kind: kind, Name: name, Namespace: b.ns, Missing: true,
		Warnings: []Warning{{
			Severity: SeverityError,
			Message:  i18n.T("%s %q is referenced but does not exist", kind, name),
			Hint:     fmt.Sprintf("kubectl get %s %s -n %s", strings.ToLower(kind), name, b.ns),
		}},
	}
	b.nodes[id] = n
	return n
}

func (b *builder) edge(t EdgeType, from, to, reason string) {
	id := string(t) + ":" + from + "->" + to
	if existing, ok := b.edges[id]; ok {
		// Same relation for multiple reasons (e.g. two env vars from one
		// ConfigMap): keep one edge, merge the reasons.
		if !strings.Contains(existing.Reason, reason) {
			existing.Reason += "; " + reason
			b.edges[id] = existing
		}
		return
	}
	b.edges[id] = Edge{ID: id, Source: from, Target: to, Type: t, Reason: reason}
}

// Build computes the graph for one namespace.
func Build(in Input) Graph {
	b := &builder{ns: in.Namespace, nodes: map[string]*Node{}, edges: map[string]Edge{}, unreadable: in.Unreadable}

	for _, d := range in.Deployments {
		b.add("Deployment", d, deploymentStatus(d))
	}
	for _, rs := range in.ReplicaSets {
		// Old ReplicaSets scaled to 0 are noise for most users.
		if rs.Spec.Replicas != nil && *rs.Spec.Replicas == 0 && rs.Status.Replicas == 0 {
			continue
		}
		b.add("ReplicaSet", rs, i18n.T("%d/%d ready", rs.Status.ReadyReplicas, replicas(rs.Spec.Replicas)))
	}
	for _, s := range in.StatefulSets {
		b.add("StatefulSet", s, i18n.T("%d/%d ready", s.Status.ReadyReplicas, replicas(s.Spec.Replicas)))
	}
	for _, d := range in.DaemonSets {
		b.add("DaemonSet", d, i18n.T("%d/%d ready", d.Status.NumberReady, d.Status.DesiredNumberScheduled))
	}
	for _, p := range in.Pods {
		n := b.add("Pod", p, podStatus(p))
		n.Warnings = append(n.Warnings, podWarnings(p)...)
	}
	for _, s := range in.Services {
		b.add("Service", s, string(s.Spec.Type))
	}
	for _, i := range in.Ingresses {
		b.add("Ingress", i, "")
	}
	for _, c := range in.ConfigMaps {
		// Every namespace gets this one automatically; hide it unless used.
		if c.Name == "kube-root-ca.crt" {
			continue
		}
		b.add("ConfigMap", c, i18n.T("%d keys", len(c.Data)+len(c.BinaryData)))
	}
	for _, s := range in.Secrets {
		b.add("Secret", s, "")
	}
	for _, c := range in.PVCs {
		b.add("PersistentVolumeClaim", c, string(c.Status.Phase))
	}
	for _, sa := range in.ServiceAccounts {
		if sa.Name == "default" {
			continue // only shown when a pod actually uses it (see below)
		}
		b.add("ServiceAccount", sa, "")
	}
	saExists := map[string]bool{}
	for _, sa := range in.ServiceAccounts {
		saExists[sa.Name] = true
	}

	b.ownerEdges(in)
	b.serviceEdges(in)
	b.ingressEdges(in)
	b.podReferenceEdges(in, saExists)

	return b.result()
}

func (b *builder) ownerEdges(in Input) {
	objs := []metav1.Object{}
	kinds := []string{}
	for _, o := range in.ReplicaSets {
		objs, kinds = append(objs, o), append(kinds, "ReplicaSet")
	}
	for _, o := range in.Pods {
		objs, kinds = append(objs, o), append(kinds, "Pod")
	}
	for i, o := range objs {
		child := NodeID(kinds[i], o.GetNamespace(), o.GetName())
		if _, shown := b.nodes[child]; !shown {
			continue
		}
		for _, ref := range o.GetOwnerReferences() {
			parent := NodeID(ref.Kind, o.GetNamespace(), ref.Name)
			if _, ok := b.nodes[parent]; !ok {
				continue // owner not in our view (e.g. a Job or a CRD)
			}
			reason := fmt.Sprintf("metadata.ownerReferences: %s %q", ref.Kind, ref.Name)
			if ref.Controller != nil && *ref.Controller {
				reason += i18n.T(" (controller: it creates, replaces and deletes this object)")
			}
			b.edge(EdgeOwns, parent, child, reason)
		}
	}
}

func (b *builder) serviceEdges(in Input) {
	for _, svc := range in.Services {
		id := NodeID("Service", svc.Namespace, svc.Name)
		if len(svc.Spec.Selector) == 0 {
			// default/kubernetes has no selector on purpose: the API server
			// maintains its own endpoints.
			apiServer := svc.Namespace == "default" && svc.Name == "kubernetes"
			if svc.Spec.Type != corev1.ServiceTypeExternalName && !apiServer {
				b.nodes[id].Warnings = append(b.nodes[id].Warnings, Warning{
					Severity: SeverityWarning,
					Message:  i18n.T("Service has no selector: endpoints must be managed by hand"),
					Hint:     fmt.Sprintf("kubectl get endpointslices -n %s -l kubernetes.io/service-name=%s", svc.Namespace, svc.Name),
				})
			}
			continue
		}
		sel := labels.SelectorFromSet(svc.Spec.Selector)
		matched := 0
		for _, p := range in.Pods {
			if sel.Matches(labels.Set(p.Labels)) {
				matched++
				b.edge(EdgeSelects, id, NodeID("Pod", p.Namespace, p.Name),
					i18n.T("spec.selector %s matches the pod's labels", sel.String()))
			}
		}
		if matched == 0 && !in.Unreadable["Pod"] {
			w := Warning{
				Severity: SeverityError,
				Message:  i18n.T("selector %s matches no pods: traffic to this Service goes nowhere", sel.String()),
				Hint:     fmt.Sprintf("kubectl get pods -n %s -l %s", svc.Namespace, sel.String()),
			}
			if near := nearMiss(svc.Spec.Selector, in.Pods); near != "" {
				w.Message += ". " + near
			}
			b.nodes[id].Warnings = append(b.nodes[id].Warnings, w)
		}
	}
}

// nearMiss finds a pod that matches all but one selector label and
// explains the difference: the classic typo-in-a-label problem.
func nearMiss(selector map[string]string, pods []*corev1.Pod) string {
	if len(selector) == 0 {
		return ""
	}
	keys := make([]string, 0, len(selector))
	for k := range selector {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, p := range pods {
		var miss []string
		sameKeyOtherValue := false
		for _, k := range keys {
			got, ok := p.Labels[k]
			switch {
			case !ok:
				miss = append(miss, i18n.T("pod %q has no label %q", p.Name, k))
			case got != selector[k]:
				sameKeyOtherValue = true
				miss = append(miss, i18n.T("pod %q has %s=%s, selector wants %s=%s", p.Name, k, got, k, selector[k]))
			}
		}
		// One mismatch is a near miss, unless the selector has a single
		// key the pod does not carry at all (then it is just unrelated).
		if len(miss) == 1 && (len(keys) > 1 || sameKeyOtherValue) {
			return i18n.T("Almost: %s", miss[0])
		}
	}
	return ""
}

func (b *builder) ingressEdges(in Input) {
	for _, ing := range in.Ingresses {
		id := NodeID("Ingress", ing.Namespace, ing.Name)
		link := func(be *networkingv1.IngressBackend, where string) {
			if be == nil || be.Service == nil {
				return
			}
			port := be.Service.Port.Name
			if port == "" {
				port = fmt.Sprint(be.Service.Port.Number)
			}
			target := b.ref("Service", be.Service.Name)
			b.edge(EdgeRoutes, id, target.ID, i18n.T("%s -> service %s port %s", where, be.Service.Name, port))
		}
		link(ing.Spec.DefaultBackend, i18n.T("default backend"))
		for _, r := range ing.Spec.Rules {
			if r.HTTP == nil {
				continue
			}
			host := r.Host
			if host == "" {
				host = "*"
			}
			for _, p := range r.HTTP.Paths {
				link(&p.Backend, i18n.T("rule %s%s", host, p.Path))
			}
		}
	}
}

func (b *builder) podReferenceEdges(in Input, saExists map[string]bool) {
	for _, p := range in.Pods {
		id := NodeID("Pod", p.Namespace, p.Name)

		for _, v := range p.Spec.Volumes {
			switch {
			case v.ConfigMap != nil:
				b.optionalRef(id, "ConfigMap", v.ConfigMap.Name, v.ConfigMap.Optional, EdgeMounts, i18n.T("volume %q", v.Name))
			case v.Secret != nil:
				b.optionalRef(id, "Secret", v.Secret.SecretName, v.Secret.Optional, EdgeMounts, i18n.T("volume %q", v.Name))
			case v.PersistentVolumeClaim != nil:
				t := b.ref("PersistentVolumeClaim", v.PersistentVolumeClaim.ClaimName)
				b.edge(EdgeMounts, id, t.ID, i18n.T("volume %q", v.Name))
			case v.Projected != nil:
				for _, s := range v.Projected.Sources {
					// Every pod gets kube-root-ca.crt via its service account token
					// volume; linking it only adds noise.
					if s.ConfigMap != nil && s.ConfigMap.Name != "kube-root-ca.crt" {
						b.optionalRef(id, "ConfigMap", s.ConfigMap.Name, s.ConfigMap.Optional, EdgeMounts, i18n.T("projected volume %q", v.Name))
					}
					if s.Secret != nil {
						b.optionalRef(id, "Secret", s.Secret.Name, s.Secret.Optional, EdgeMounts, i18n.T("projected volume %q", v.Name))
					}
				}
			}
		}

		containers := append(append([]corev1.Container{}, p.Spec.InitContainers...), p.Spec.Containers...)
		for _, c := range containers {
			for _, ef := range c.EnvFrom {
				if ef.ConfigMapRef != nil {
					b.optionalRef(id, "ConfigMap", ef.ConfigMapRef.Name, ef.ConfigMapRef.Optional, EdgeEnv, i18n.T("container %q envFrom", c.Name))
				}
				if ef.SecretRef != nil {
					b.optionalRef(id, "Secret", ef.SecretRef.Name, ef.SecretRef.Optional, EdgeEnv, i18n.T("container %q envFrom", c.Name))
				}
			}
			for _, e := range c.Env {
				if e.ValueFrom == nil {
					continue
				}
				if r := e.ValueFrom.ConfigMapKeyRef; r != nil {
					b.optionalRef(id, "ConfigMap", r.Name, r.Optional, EdgeEnv, i18n.T("container %q env %s (key %s)", c.Name, e.Name, r.Key))
				}
				if r := e.ValueFrom.SecretKeyRef; r != nil {
					b.optionalRef(id, "Secret", r.Name, r.Optional, EdgeEnv, i18n.T("container %q env %s (key %s)", c.Name, e.Name, r.Key))
				}
			}
		}

		sa := p.Spec.ServiceAccountName
		if sa == "" {
			sa = "default"
		}
		saID := NodeID("ServiceAccount", p.Namespace, sa)
		if _, ok := b.nodes[saID]; !ok && saExists[sa] {
			b.nodes[saID] = &Node{ID: saID, Kind: "ServiceAccount", Name: sa, Namespace: p.Namespace}
		}
		t := b.ref("ServiceAccount", sa)
		b.edge(EdgeIdentity, id, t.ID, i18n.T("spec.serviceAccountName: the pod talks to the API server as this identity"))
	}
}

// optionalRef links to a referenced object; a missing object is only an
// error when the reference is not marked optional.
func (b *builder) optionalRef(from, kind, name string, optional *bool, t EdgeType, reason string) {
	if optional != nil && *optional {
		if _, ok := b.nodes[NodeID(kind, b.ns, name)]; !ok {
			return
		}
	}
	target := b.ref(kind, name)
	b.edge(t, from, target.ID, reason)
}

func (b *builder) result() Graph {
	g := Graph{Nodes: make([]Node, 0, len(b.nodes)), Edges: make([]Edge, 0, len(b.edges)), Unreadable: []string{}}
	for kind, yes := range b.unreadable {
		if yes {
			g.Unreadable = append(g.Unreadable, kind)
		}
	}
	sort.Strings(g.Unreadable)
	for _, n := range b.nodes {
		g.Nodes = append(g.Nodes, *n)
	}
	for _, e := range b.edges {
		g.Edges = append(g.Edges, e)
	}
	sort.Slice(g.Nodes, func(i, j int) bool { return g.Nodes[i].ID < g.Nodes[j].ID })
	sort.Slice(g.Edges, func(i, j int) bool { return g.Edges[i].ID < g.Edges[j].ID })
	return g
}

func replicas(r *int32) int32 {
	if r == nil {
		return 1
	}
	return *r
}

func deploymentStatus(d *appsv1.Deployment) string {
	return i18n.T("%d/%d ready", d.Status.ReadyReplicas, replicas(d.Spec.Replicas))
}

func podStatus(p *corev1.Pod) string {
	if p.DeletionTimestamp != nil {
		return "Terminating"
	}
	for _, cs := range p.Status.ContainerStatuses {
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
			return cs.State.Waiting.Reason
		}
		if cs.State.Terminated != nil && cs.State.Terminated.Reason != "" {
			return cs.State.Terminated.Reason
		}
	}
	return string(p.Status.Phase)
}

// waitingHints explains the most common reasons a container is stuck.
var waitingHints = map[string]string{
	"ImagePullBackOff":           "The image cannot be pulled: check the image name/tag and imagePullSecrets.",
	"ErrImagePull":               "The image cannot be pulled: check the image name/tag and imagePullSecrets.",
	"CrashLoopBackOff":           "The container starts and exits again; look at the logs of the previous run (kubectl logs --previous).",
	"CreateContainerConfigError": "A referenced ConfigMap/Secret or key is missing.",
	"InvalidImageName":           "The image reference is not valid.",
}

func podWarnings(p *corev1.Pod) []Warning {
	var ws []Warning
	for _, cs := range p.Status.ContainerStatuses {
		if w := cs.State.Waiting; w != nil {
			if hint, ok := waitingHints[w.Reason]; ok {
				msg := fmt.Sprintf("container %q: %s", cs.Name, w.Reason)
				if w.Message != "" {
					msg += ": " + w.Message
				}
				ws = append(ws, Warning{Severity: SeverityError, Message: msg, Hint: i18n.Text(hint)})
			}
		}
		if t := cs.LastTerminationState.Terminated; t != nil && t.Reason == "OOMKilled" {
			ws = append(ws, Warning{
				Severity: SeverityWarning,
				Message:  i18n.T("container %q was OOMKilled earlier", cs.Name),
				Hint:     i18n.T("It used more memory than resources.limits.memory allows."),
			})
		}
	}
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse {
			ws = append(ws, Warning{Severity: SeverityError, Message: i18n.T("Not scheduled: %s", c.Message),
				Hint: i18n.T("No node satisfies the pod's requests, nodeSelector, affinity or tolerations.")})
		}
	}
	return ws
}
