package graph

import (
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const ns = "shop"

func meta(name string, lbls map[string]string, owner ...metav1.OwnerReference) metav1.ObjectMeta {
	return metav1.ObjectMeta{Name: name, Namespace: ns, Labels: lbls, OwnerReferences: owner}
}

func ctrl(kind, name string) metav1.OwnerReference {
	t := true
	return metav1.OwnerReference{Kind: kind, Name: name, Controller: &t}
}

func ptr[T any](v T) *T { return &v }

func fixture() Input {
	return Input{
		Namespace:   ns,
		Deployments: []*appsv1.Deployment{{ObjectMeta: meta("web", nil), Spec: appsv1.DeploymentSpec{Replicas: ptr[int32](2)}}},
		ReplicaSets: []*appsv1.ReplicaSet{
			{ObjectMeta: meta("web-abc", nil, ctrl("Deployment", "web")), Spec: appsv1.ReplicaSetSpec{Replicas: ptr[int32](2)}},
			{ObjectMeta: meta("web-old", nil, ctrl("Deployment", "web")), Spec: appsv1.ReplicaSetSpec{Replicas: ptr[int32](0)}},
		},
		Pods: []*corev1.Pod{{
			ObjectMeta: meta("web-abc-1", map[string]string{"app": "web", "tier": "frontend"}, ctrl("ReplicaSet", "web-abc")),
			Spec: corev1.PodSpec{
				ServiceAccountName: "web-sa",
				Volumes: []corev1.Volume{
					{Name: "cfg", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: "web-config"}}}},
					{Name: "data", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "web-data"}}},
				},
				Containers: []corev1.Container{{
					Name: "app",
					Env: []corev1.EnvVar{{Name: "DB_PASSWORD", ValueFrom: &corev1.EnvVarSource{
						SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "db"}, Key: "password"}}}},
					EnvFrom: []corev1.EnvFromSource{{ConfigMapRef: &corev1.ConfigMapEnvSource{
						LocalObjectReference: corev1.LocalObjectReference{Name: "optional-cfg"}, Optional: ptr(true)}}},
				}},
			},
			Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
				Name: "app", State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff"}}}}},
		}},
		Services: []*corev1.Service{
			{ObjectMeta: meta("web", nil), Spec: corev1.ServiceSpec{Selector: map[string]string{"app": "web"}}},
			{ObjectMeta: meta("web-typo", nil), Spec: corev1.ServiceSpec{Selector: map[string]string{"app": "wbe", "tier": "frontend"}}},
		},
		Ingresses: []*networkingv1.Ingress{{
			ObjectMeta: meta("web", nil),
			Spec: networkingv1.IngressSpec{Rules: []networkingv1.IngressRule{{Host: "shop.example", IngressRuleValue: networkingv1.IngressRuleValue{
				HTTP: &networkingv1.HTTPIngressRuleValue{Paths: []networkingv1.HTTPIngressPath{
					{Path: "/", Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: "web", Port: networkingv1.ServiceBackendPort{Number: 80}}}},
					{Path: "/api", Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: "api", Port: networkingv1.ServiceBackendPort{Name: "http"}}}},
				}}}}}},
		}},
		ConfigMaps:      []*corev1.ConfigMap{{ObjectMeta: meta("web-config", nil)}, {ObjectMeta: meta("kube-root-ca.crt", nil)}},
		Secrets:         []*metav1.PartialObjectMetadata{{ObjectMeta: meta("db", nil)}},
		ServiceAccounts: []*corev1.ServiceAccount{{ObjectMeta: meta("default", nil)}, {ObjectMeta: meta("web-sa", nil)}},
	}
}

func index(g Graph) (map[string]Node, map[string]Edge) {
	nodes := map[string]Node{}
	for _, n := range g.Nodes {
		nodes[n.ID] = n
	}
	edges := map[string]Edge{}
	for _, e := range g.Edges {
		edges[string(e.Type)+" "+e.Source+" "+e.Target] = e
	}
	return nodes, edges
}

func TestBuild(t *testing.T) {
	g := Build(fixture())
	nodes, edges := index(g)

	wantEdges := []string{
		"owns Deployment/shop/web ReplicaSet/shop/web-abc",
		"owns ReplicaSet/shop/web-abc Pod/shop/web-abc-1",
		"selects Service/shop/web Pod/shop/web-abc-1",
		"routes Ingress/shop/web Service/shop/web",
		"routes Ingress/shop/web Service/shop/api",
		"mounts Pod/shop/web-abc-1 ConfigMap/shop/web-config",
		"mounts Pod/shop/web-abc-1 PersistentVolumeClaim/shop/web-data",
		"env Pod/shop/web-abc-1 Secret/shop/db",
		"identity Pod/shop/web-abc-1 ServiceAccount/shop/web-sa",
	}
	for _, k := range wantEdges {
		if _, ok := edges[k]; !ok {
			t.Errorf("missing edge %q", k)
		}
	}
	if len(edges) != len(wantEdges) {
		t.Errorf("got %d edges, want %d: %v", len(edges), len(wantEdges), g.Edges)
	}

	for _, hidden := range []string{"ReplicaSet/shop/web-old", "ConfigMap/shop/kube-root-ca.crt", "ServiceAccount/shop/default", "ConfigMap/shop/optional-cfg"} {
		if _, ok := nodes[hidden]; ok {
			t.Errorf("node %s should be hidden", hidden)
		}
	}

	for _, missing := range []string{"Service/shop/api", "PersistentVolumeClaim/shop/web-data"} {
		if !nodes[missing].Missing {
			t.Errorf("%s should be marked missing", missing)
		}
	}

	typo := nodes["Service/shop/web-typo"]
	if len(typo.Warnings) != 1 || !strings.Contains(typo.Warnings[0].Message, "has app=web, selector wants app=wbe") {
		t.Errorf("expected near-miss warning on web-typo, got %+v", typo.Warnings)
	}

	pod := nodes["Pod/shop/web-abc-1"]
	if pod.Status != "ImagePullBackOff" || len(pod.Warnings) != 1 {
		t.Errorf("pod status/warnings wrong: %q %+v", pod.Status, pod.Warnings)
	}

	if s := edges["owns ReplicaSet/shop/web-abc Pod/shop/web-abc-1"].Reason; !strings.Contains(s, "ownerReferences") {
		t.Errorf("owner edge should explain itself, got %q", s)
	}
}

func TestDefaultServiceAccountShownWhenUsed(t *testing.T) {
	in := Input{
		Namespace:       ns,
		Pods:            []*corev1.Pod{{ObjectMeta: meta("p", nil)}},
		ServiceAccounts: []*corev1.ServiceAccount{{ObjectMeta: meta("default", nil)}},
	}
	nodes, edges := index(Build(in))
	if n, ok := nodes["ServiceAccount/shop/default"]; !ok || n.Missing {
		t.Fatalf("default SA should be shown and not missing: %+v", n)
	}
	if _, ok := edges["identity Pod/shop/p ServiceAccount/shop/default"]; !ok {
		t.Fatal("missing identity edge")
	}
}

func TestKubeRootCAProjectedVolumeHidden(t *testing.T) {
	in := Input{
		Namespace:  ns,
		ConfigMaps: []*corev1.ConfigMap{{ObjectMeta: meta("kube-root-ca.crt", nil)}},
		Pods: []*corev1.Pod{{ObjectMeta: meta("p", nil), Spec: corev1.PodSpec{
			Volumes: []corev1.Volume{{Name: "kube-api-access", VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{
				Sources: []corev1.VolumeProjection{{ConfigMap: &corev1.ConfigMapProjection{
					LocalObjectReference: corev1.LocalObjectReference{Name: "kube-root-ca.crt"}}}}}}}},
		}}},
	}
	nodes, edges := index(Build(in))
	if n, ok := nodes["ConfigMap/shop/kube-root-ca.crt"]; ok {
		t.Errorf("kube-root-ca.crt should be hidden, got %+v", n)
	}
	if _, ok := edges["mounts Pod/shop/p ConfigMap/shop/kube-root-ca.crt"]; ok {
		t.Error("projected kube-root-ca.crt should not get an edge")
	}
}

func TestAPIServerServiceNoWarning(t *testing.T) {
	in := Input{
		Namespace: "default",
		Services: []*corev1.Service{
			{ObjectMeta: metav1.ObjectMeta{Name: "kubernetes", Namespace: "default"}},
			{ObjectMeta: metav1.ObjectMeta{Name: "manual", Namespace: "default"}},
		},
	}
	nodes, _ := index(Build(in))
	if w := nodes["Service/default/kubernetes"].Warnings; len(w) != 0 {
		t.Errorf("default/kubernetes should have no warnings, got %+v", w)
	}
	if w := nodes["Service/default/manual"].Warnings; len(w) != 1 {
		t.Errorf("other selectorless Service should still warn, got %+v", w)
	}
}

func TestEdgeReasonsMerge(t *testing.T) {
	ref := func(key string) corev1.EnvVar {
		return corev1.EnvVar{Name: key, ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: "cfg"}, Key: key}}}
	}
	in := Input{
		Namespace:  ns,
		ConfigMaps: []*corev1.ConfigMap{{ObjectMeta: meta("cfg", nil)}},
		Pods: []*corev1.Pod{{ObjectMeta: meta("p", nil), Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "c", Env: []corev1.EnvVar{ref("A"), ref("B")}}}}}},
	}
	_, edges := index(Build(in))
	e := edges["env Pod/shop/p ConfigMap/shop/cfg"]
	if !strings.Contains(e.Reason, "env A") || !strings.Contains(e.Reason, "env B") {
		t.Fatalf("reasons not merged: %q", e.Reason)
	}
}

func TestUnreadableKindsAreNotReportedAsProblems(t *testing.T) {
	in := fixture()
	in.Pods = nil
	in.Services = in.Services[:1]
	in.Unreadable = map[string]bool{"Pod": true}
	for _, n := range Build(in).Nodes {
		if n.Kind == "Service" && n.Name == "web" && len(n.Warnings) > 0 {
			t.Errorf("without pod rights nobody knows whether the selector matches: %+v", n.Warnings)
		}
	}
}
