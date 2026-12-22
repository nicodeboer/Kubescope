package kube

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pmezard/go-difflib/difflib"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/yaml"

	"kubescope/internal/i18n"
)

// Action is a change the user wants to make.
type Action struct {
	Type      string `json:"type"` // "scale" or "restart"
	Kind      string `json:"kind"` // Deployment, StatefulSet, DaemonSet
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Replicas  int32  `json:"replicas"` // for "scale"
}

// Plan is the result of a server-side dry-run: what would change, and how
// you would do the same with kubectl. Apply it by PlanID.
type Plan struct {
	PlanID      string   `json:"planId"`
	Summary     string   `json:"summary"`
	Explanation string   `json:"explanation"`
	Kubectl     string   `json:"kubectl"`
	Patch       string   `json:"patch"`
	Diff        string   `json:"diff"`
	Warnings    []string `json:"warnings"`
	// Production is true when the context name looks like production; the
	// UI then asks the user to type the object name to confirm.
	Production bool `json:"production"`
}

// plannedPatch is what Apply sends: exactly the patch that was dry-run,
// pinned to the resourceVersion that was shown.
type plannedPatch struct {
	action  Action
	patch   []byte
	created time.Time
}

// planTTL bounds how long a reviewed plan stays valid.
const planTTL = 5 * time.Minute

type planStore struct {
	mu    sync.Mutex
	plans map[string]plannedPatch
}

var productionName = regexp.MustCompile(`(?i)(^|[^a-z])(prod|production|prd|live)([^a-z]|$)`)

// LooksLikeProduction reports whether a context name suggests production.
func LooksLikeProduction(contextName string) bool {
	return productionName.MatchString(contextName)
}

var workloadResources = map[string]schema.GroupVersionResource{
	"Deployment":  {Group: "apps", Version: "v1", Resource: "deployments"},
	"StatefulSet": {Group: "apps", Version: "v1", Resource: "statefulsets"},
	"DaemonSet":   {Group: "apps", Version: "v1", Resource: "daemonsets"},
}

// AllowedActions lists which actions a kind supports.
func AllowedActions(kind string) []string {
	switch kind {
	case "Deployment", "StatefulSet":
		return []string{"scale", "restart"}
	case "DaemonSet":
		return []string{"restart"}
	}
	return []string{}
}

// buildPatch returns the JSON merge patch for an action, pinned to rv.
// Including metadata.resourceVersion makes the API server reject the
// patch if the object changed after the user reviewed the diff.
func buildPatch(a Action, rv string, now time.Time) ([]byte, string, error) {
	res := strings.ToLower(a.Kind)
	var spec map[string]any
	var kubectl string
	switch a.Type {
	case "scale":
		if a.Kind == "DaemonSet" {
			return nil, "", i18n.Errorf("a DaemonSet runs one pod per node and cannot be scaled")
		}
		if a.Replicas < 0 {
			return nil, "", i18n.Errorf("replicas cannot be negative")
		}
		spec = map[string]any{"replicas": a.Replicas}
		kubectl = fmt.Sprintf("kubectl scale %s/%s -n %s --replicas=%d", res, a.Name, a.Namespace, a.Replicas)
	case "restart":
		// This is exactly what `kubectl rollout restart` does: change an
		// annotation on the pod template, so the controller rolls out new pods.
		spec = map[string]any{"template": map[string]any{"metadata": map[string]any{"annotations": map[string]any{
			"kubectl.kubernetes.io/restartedAt": now.UTC().Format(time.RFC3339),
		}}}}
		kubectl = fmt.Sprintf("kubectl rollout restart %s/%s -n %s", res, a.Name, a.Namespace)
	default:
		return nil, "", i18n.Errorf("unknown action %q", a.Type)
	}
	if _, ok := workloadResources[a.Kind]; !ok {
		return nil, "", i18n.Errorf("actions on %s are not supported", a.Kind)
	}
	patch, err := json.Marshal(map[string]any{
		"metadata": map[string]any{"resourceVersion": rv},
		"spec":     spec,
	})
	return patch, kubectl, err
}

// PlanAction dry-runs an action on the server and returns the diff.
func (c *Cluster) PlanAction(ctx context.Context, a Action) (Plan, error) {
	gvr, ok := workloadResources[a.Kind]
	if !ok {
		return Plan{}, i18n.Errorf("actions on %s are not supported", a.Kind)
	}
	ri := c.dynamic.Resource(gvr).Namespace(a.Namespace)

	// Read the live object (not the cache) so the diff starts from the truth.
	live, err := ri.Get(ctx, a.Name, metav1.GetOptions{})
	if err != nil {
		return Plan{}, err
	}
	patch, kubectl, err := buildPatch(a, live.GetResourceVersion(), time.Now())
	if err != nil {
		return Plan{}, err
	}
	after, err := ri.Patch(ctx, a.Name, types.MergePatchType, patch, metav1.PatchOptions{DryRun: []string{metav1.DryRunAll}})
	if err != nil {
		return Plan{}, i18n.Errorf("dry-run rejected by the API server: %w", err)
	}

	diff, err := diffObjects(live.Object, after.Object)
	if err != nil {
		return Plan{}, err
	}

	p := Plan{
		Kubectl:    kubectl,
		Patch:      string(patch),
		Diff:       diff,
		Warnings:   []string{},
		Production: LooksLikeProduction(c.Context),
	}
	switch a.Type {
	case "scale":
		var current int64 = 1
		if v, found, _ := unstructuredInt(live.Object, "spec", "replicas"); found {
			current = v
		}
		p.Summary = i18n.T("Scale %s %s from %d to %d replicas", a.Kind, a.Name, current, a.Replicas)
		p.Explanation = i18n.T("Only spec.replicas changes. The controller then creates or removes pods until the actual number matches.")
		if a.Replicas == 0 {
			p.Warnings = append(p.Warnings, i18n.T("Scaling to 0 stops every pod: the app is unavailable until you scale up again."))
		}
		if int64(a.Replicas) == current {
			p.Warnings = append(p.Warnings, i18n.T("This is already the current number of replicas: nothing will change."))
		}
		p.Warnings = append(p.Warnings, c.hpaWarnings(ctx, a)...)
	case "restart":
		p.Summary = i18n.T("Restart all pods of %s %s", a.Kind, a.Name)
		p.Explanation = i18n.T("Kubernetes has no restart command. Changing an annotation on the pod template makes it a new version, so the controller replaces the pods one by one, following the rollout strategy.")
	}

	id := make([]byte, 8)
	_, _ = rand.Read(id)
	p.PlanID = hex.EncodeToString(id)
	c.plans.mu.Lock()
	if c.plans.plans == nil {
		c.plans.plans = map[string]plannedPatch{}
	}
	for k, v := range c.plans.plans {
		if time.Since(v.created) > planTTL {
			delete(c.plans.plans, k)
		}
	}
	c.plans.plans[p.PlanID] = plannedPatch{action: a, patch: patch, created: time.Now()}
	c.plans.mu.Unlock()
	return p, nil
}

// ApplyPlan sends exactly the patch that was dry-run in PlanAction.
func (c *Cluster) ApplyPlan(ctx context.Context, planID string) error {
	c.plans.mu.Lock()
	pp, ok := c.plans.plans[planID]
	delete(c.plans.plans, planID) // a plan is used at most once
	c.plans.mu.Unlock()
	if !ok || time.Since(pp.created) > planTTL {
		return i18n.Errorf("this plan expired; review the change again")
	}
	gvr := workloadResources[pp.action.Kind]
	_, err := c.dynamic.Resource(gvr).Namespace(pp.action.Namespace).
		Patch(ctx, pp.action.Name, types.MergePatchType, pp.patch, metav1.PatchOptions{})
	if apierrors.IsConflict(err) {
		return i18n.Errorf("%s %s changed after you reviewed the diff; nothing was applied. Review it again", pp.action.Kind, pp.action.Name)
	}
	return err
}

func (c *Cluster) hpaWarnings(ctx context.Context, a Action) []string {
	return hpaWarnings(ctx, c.client, a)
}

func hpaWarnings(ctx context.Context, client kubernetes.Interface, a Action) []string {
	list, err := client.AutoscalingV2().HorizontalPodAutoscalers(a.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil // no permission to read HPAs: just no warning
	}
	var out []string
	for _, h := range list.Items {
		if h.Spec.ScaleTargetRef.Kind == a.Kind && h.Spec.ScaleTargetRef.Name == a.Name {
			min := int32(1)
			if h.Spec.MinReplicas != nil {
				min = *h.Spec.MinReplicas
			}
			out = append(out, i18n.T("HorizontalPodAutoscaler %q manages this %s (min %d, max %d): it will soon override the replica count you set. Change the HPA instead.",
				h.Name, a.Kind, min, h.Spec.MaxReplicas))
		}
	}
	return out
}

// diffObjects renders a unified diff of the parts of two objects a user
// cares about: no status, managedFields or bookkeeping metadata.
func diffObjects(before, after map[string]any) (string, error) {
	a, err := cleanYAML(before)
	if err != nil {
		return "", err
	}
	b, err := cleanYAML(after)
	if err != nil {
		return "", err
	}
	return difflib.GetUnifiedDiffString(difflib.UnifiedDiff{
		A: difflib.SplitLines(a), B: difflib.SplitLines(b),
		FromFile: "live", ToFile: "after change", Context: 3,
	})
}

func cleanYAML(obj map[string]any) (string, error) {
	o := runtime.DeepCopyJSON(obj)
	delete(o, "status")
	if md, ok := o["metadata"].(map[string]any); ok {
		for _, k := range []string{"managedFields", "resourceVersion", "generation", "uid", "creationTimestamp"} {
			delete(md, k)
		}
	}
	out, err := yaml.Marshal(o)
	return string(out), err
}

func unstructuredInt(obj map[string]any, path ...string) (int64, bool, error) {
	var cur any = obj
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return 0, false, nil
		}
		cur, ok = m[p]
		if !ok {
			return 0, false, nil
		}
	}
	switch v := cur.(type) {
	case int64:
		return v, true, nil
	case float64:
		return int64(v), true, nil
	case json.Number:
		n, err := v.Int64()
		return n, err == nil, err
	}
	return 0, false, nil
}
