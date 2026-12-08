package kube

import (
	"context"
	"strings"
	"testing"
	"time"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestBuildPatch(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		a           Action
		wantPatch   string
		wantKubectl string
		wantErr     string
	}{
		{
			a:           Action{Type: "scale", Kind: "Deployment", Namespace: "shop", Name: "web", Replicas: 3},
			wantPatch:   `{"metadata":{"resourceVersion":"42"},"spec":{"replicas":3}}`,
			wantKubectl: "kubectl scale deployment/web -n shop --replicas=3",
		},
		{
			a:           Action{Type: "restart", Kind: "StatefulSet", Namespace: "db", Name: "pg"},
			wantPatch:   `{"metadata":{"resourceVersion":"42"},"spec":{"template":{"metadata":{"annotations":{"kubectl.kubernetes.io/restartedAt":"2026-12-08T12:00:00Z"}}}}}`,
			wantKubectl: "kubectl rollout restart statefulset/pg -n db",
		},
		{a: Action{Type: "scale", Kind: "DaemonSet", Name: "x"}, wantErr: "cannot be scaled"},
		{a: Action{Type: "scale", Kind: "Deployment", Name: "x", Replicas: -1}, wantErr: "negative"},
		{a: Action{Type: "delete", Kind: "Deployment", Name: "x"}, wantErr: "unknown action"},
		{a: Action{Type: "restart", Kind: "Pod", Name: "x"}, wantErr: "not supported"},
	}
	for _, c := range cases {
		patch, kubectl, err := buildPatch(c.a, "42", now)
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("%+v: want error %q, got %v", c.a, c.wantErr, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%+v: %v", c.a, err)
		}
		if string(patch) != c.wantPatch {
			t.Errorf("patch:\n got %s\nwant %s", patch, c.wantPatch)
		}
		if kubectl != c.wantKubectl {
			t.Errorf("kubectl: got %q, want %q", kubectl, c.wantKubectl)
		}
	}
}

func TestLooksLikeProduction(t *testing.T) {
	for name, want := range map[string]bool{
		"prod": true, "gke_acme_europe-west4_prod-cluster": true, "Production": true, "eks-prd": true, "live-eu": true,
		"kind-kubescope": false, "staging": false, "product-team-dev": false, "deliverables": false,
	} {
		if got := LooksLikeProduction(name); got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestDiffObjectsHidesNoise(t *testing.T) {
	before := map[string]any{
		"metadata": map[string]any{"name": "web", "resourceVersion": "1", "managedFields": []any{"x"}},
		"spec":     map[string]any{"replicas": int64(2)},
		"status":   map[string]any{"readyReplicas": int64(2)},
	}
	after := map[string]any{
		"metadata": map[string]any{"name": "web", "resourceVersion": "2", "managedFields": []any{"y"}},
		"spec":     map[string]any{"replicas": int64(5)},
		"status":   map[string]any{"readyReplicas": int64(0)},
	}
	d, err := diffObjects(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d, "-  replicas: 2") || !strings.Contains(d, "+  replicas: 5") {
		t.Errorf("diff misses the replica change:\n%s", d)
	}
	for _, noise := range []string{"resourceVersion", "managedFields", "readyReplicas"} {
		if strings.Contains(d, noise) {
			t.Errorf("diff should not mention %s:\n%s", noise, d)
		}
	}
}

func TestHPAWarnings(t *testing.T) {
	min := int32(2)
	client := fake.NewClientset(&autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "shop"},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{Kind: "Deployment", Name: "web"},
			MinReplicas:    &min, MaxReplicas: 10,
		},
	})
	w := hpaWarnings(context.Background(), client, Action{Kind: "Deployment", Namespace: "shop", Name: "web"})
	if len(w) != 1 || !strings.Contains(w[0], "min 2, max 10") {
		t.Errorf("got %v", w)
	}
	if w := hpaWarnings(context.Background(), client, Action{Kind: "Deployment", Namespace: "shop", Name: "api"}); len(w) != 0 {
		t.Errorf("unrelated deployment got warnings: %v", w)
	}
}
