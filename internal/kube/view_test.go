package kube

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	authv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	metafake "k8s.io/client-go/metadata/fake"
	clienttesting "k8s.io/client-go/testing"
)

// testCluster connects to a fake API server where allowed decides on access.
// Like a real one, it refuses lists and watches the user has no rights for.
func testCluster(t *testing.T, allowed func(ns, resource string) bool, setup ...func(*fake.Clientset)) (*Cluster, *fake.Clientset, error) {
	t.Helper()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "mine"},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", EnvFrom: []corev1.EnvFromSource{
			{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "db"}}}}}}},
	}
	client := fake.NewClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "mine"}}, pod)
	client.PrependReactor("create", "selfsubjectaccessreviews", func(a clienttesting.Action) (bool, runtime.Object, error) {
		r := a.(clienttesting.CreateAction).GetObject().(*authv1.SelfSubjectAccessReview).DeepCopy()
		r.Status.Allowed = allowed(r.Spec.ResourceAttributes.Namespace, r.Spec.ResourceAttributes.Resource)
		return true, r, nil
	})
	client.PrependReactor("list", "*", func(a clienttesting.Action) (bool, runtime.Object, error) {
		if !allowed(a.GetNamespace(), a.GetResource().Resource) {
			return true, nil, errors.New("forbidden")
		}
		return false, nil, nil
	})
	for _, s := range setup {
		s(client)
	}
	scheme := metafake.NewTestScheme()
	if err := metav1.AddMetaToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	c, err := connect(context.Background(), "test", client, metafake.NewSimpleMetadataClient(scheme), nil, nil)
	if err == nil {
		t.Cleanup(c.Close)
	}
	return c, client, err
}

func TestClusterWideRights(t *testing.T) {
	c, _, err := testCluster(t, func(string, string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if !c.ClusterWide() || !c.CanListNamespaces() {
		t.Fatal("want one cluster-wide view with namespaces")
	}
	g, err := c.Graph("mine")
	if err != nil || len(g.Unreadable) != 0 {
		t.Fatalf("graph: %v, unreadable %v", err, g.Unreadable)
	}
}

func TestNamespaceRightsOnly(t *testing.T) {
	c, _, err := testCluster(t, func(ns, resource string) bool { return ns == "mine" && resource != "secrets" })
	if err != nil {
		t.Fatalf("connect must work without cluster-wide rights: %v", err)
	}
	if c.ClusterWide() || c.CanListNamespaces() {
		t.Fatal("want per-namespace loading without a namespace list")
	}
	if ns, err := c.Namespaces(); err != nil || ns == nil || len(ns) != 0 {
		t.Fatalf("namespaces = %v, %v; want empty, not nil", ns, err)
	}
	g, err := c.Graph("mine")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.Unreadable, []string{"Secret"}) {
		t.Errorf("unreadable = %v", g.Unreadable)
	}
	found := map[string]bool{}
	for _, n := range g.Nodes {
		found[n.ID] = true
		if n.Kind == "Secret" && (n.Missing || len(n.Warnings) > 0) {
			t.Errorf("an unreadable secret must not be reported as missing: %+v", n)
		}
	}
	if !found["Pod/mine/web"] || !found["Secret/mine/db"] {
		t.Errorf("nodes = %v", found)
	}
	if cs, err := c.Containers("mine", "web"); err != nil || !slices.Equal(cs, []string{"app"}) {
		t.Errorf("containers = %v, %v", cs, err)
	}
	if _, err := c.YAML("Secret", "mine", "db"); err == nil || !strings.Contains(err.Error(), "rights") {
		t.Errorf("YAML of an unreadable kind: %v", err)
	}
	if _, err := c.Graph("other"); err == nil || !strings.Contains(err.Error(), "no read rights") {
		t.Errorf("graph of a forbidden namespace: %v", err)
	}
}

func TestNamespaceListWithoutWatch(t *testing.T) {
	// The access check refuses namespaces (no watch), but listing them works.
	c, _, err := testCluster(t, func(ns, _ string) bool { return ns == "mine" }, func(client *fake.Clientset) {
		client.PrependReactor("list", "namespaces", func(clienttesting.Action) (bool, runtime.Object, error) {
			return true, &corev1.NamespaceList{Items: []corev1.Namespace{
				{ObjectMeta: metav1.ObjectMeta{Name: "other"}}, {ObjectMeta: metav1.ObjectMeta{Name: "mine"}},
			}}, nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	ns, err := c.Namespaces()
	if err != nil || !c.CanListNamespaces() || !slices.Equal(ns, []string{"mine", "other"}) {
		t.Errorf("namespaces = %v, %v", ns, err)
	}
}

func TestSyncTimeoutNamesTheKind(t *testing.T) {
	old := syncTimeout
	syncTimeout = 500 * time.Millisecond
	t.Cleanup(func() { syncTimeout = old })

	c, client, err := testCluster(t, func(ns, _ string) bool { return ns != "" })
	if err != nil {
		t.Fatal(err)
	}
	client.PrependReactor("list", "configmaps", func(clienttesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("backend is down")
	})
	_, err = c.Graph("mine")
	if err == nil || !strings.Contains(err.Error(), "ConfigMap: ") || !strings.Contains(err.Error(), "backend is down") {
		t.Errorf("error must name the kind and the cause: %v", err)
	}
	if err != nil && strings.Contains(err.Error(), "Pod:") {
		t.Errorf("Pod did load: %v", err)
	}
}
