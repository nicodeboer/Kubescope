// Package explain holds the "learn while you click" content: what a kind
// is for, which fields matter, common pitfalls, and the kubectl commands
// that do what the UI shows.
package explain

import (
	"fmt"

	"kubescope/internal/i18n"
)

// KindInfo is a short, plain-language explanation of a resource kind.
type KindInfo struct {
	Kind      string   `json:"kind"`
	Summary   string   `json:"summary"`
	KeyFields []string `json:"keyFields"`
	Pitfalls  []string `json:"pitfalls"`
}

// Command is a kubectl equivalent of something the UI does or shows.
type Command struct {
	Label   string `json:"label"`
	Command string `json:"command"`
}

var kinds = map[string]KindInfo{
	"Deployment": {
		Summary: "Describes the desired state of a stateless app: which pod template, how many replicas, how to roll out changes. It does not run pods itself: it creates a ReplicaSet per version of the pod template.",
		KeyFields: []string{
			"spec.replicas: how many pods you want",
			"spec.selector: which pods belong to it (immutable after creation)",
			"spec.template: the pod blueprint; changing it starts a rollout",
			"spec.strategy: RollingUpdate (maxSurge/maxUnavailable) or Recreate",
		},
		Pitfalls: []string{
			"A HorizontalPodAutoscaler overrides spec.replicas: change the HPA instead.",
			"Changing a ConfigMap does not restart pods; use `kubectl rollout restart`.",
		},
	},
	"ReplicaSet": {
		Summary:   "Keeps N identical pods running. Created and managed by a Deployment: each change to the pod template gives a new ReplicaSet, the old one is scaled to 0 and kept for rollback.",
		KeyFields: []string{"spec.replicas", "spec.selector", "metadata.ownerReferences: the Deployment that controls it"},
		Pitfalls:  []string{"Do not edit a ReplicaSet owned by a Deployment: the Deployment will undo your change."},
	},
	"StatefulSet": {
		Summary:   "Like a Deployment, but every pod has a stable name (app-0, app-1) and its own PersistentVolumeClaim. For databases and other stateful workloads.",
		KeyFields: []string{"spec.serviceName: the headless Service that gives pods stable DNS", "spec.volumeClaimTemplates: one PVC per pod"},
		Pitfalls:  []string{"Deleting a StatefulSet keeps its PVCs (and data) by default."},
	},
	"DaemonSet": {
		Summary:   "Runs one pod on every (matching) node: log shippers, node exporters, CNI agents.",
		KeyFields: []string{"spec.template", "spec.template.spec.tolerations: needed to run on tainted nodes such as control-plane nodes"},
	},
	"Pod": {
		Summary: "The smallest unit that runs: one or more containers sharing network and volumes, scheduled on one node. Pods are disposable: their controller replaces them, so never fix a pod by hand.",
		KeyFields: []string{
			"metadata.labels: how Services and controllers find this pod",
			"spec.containers[].resources: requests drive scheduling, limits cap usage",
			"spec.containers[].readinessProbe: only ready pods receive Service traffic",
			"status.phase and status.containerStatuses: what is actually happening",
		},
		Pitfalls: []string{
			"Pending usually means no node fits the requests, nodeSelector or tolerations.",
			"CrashLoopBackOff: read the logs of the previous run with `kubectl logs --previous`.",
		},
	},
	"Service": {
		Summary: "A stable virtual IP and DNS name (name.namespace.svc) in front of a changing set of pods. It finds its pods with a label selector, not by name.",
		KeyFields: []string{
			"spec.selector: labels a pod must have (all of them) to receive traffic",
			"spec.ports[].targetPort: the container port, by number or by name",
			"spec.type: ClusterIP (internal), NodePort, LoadBalancer or ExternalName",
		},
		Pitfalls: []string{
			"A typo in a selector label gives a Service with no endpoints: no error, just no traffic.",
			"Pods that are not Ready are left out of the endpoints.",
		},
	},
	"Ingress": {
		Summary:   "HTTP(S) routing from outside the cluster to Services, by host and path. Needs an ingress controller (nginx, Traefik, ...) to do anything.",
		KeyFields: []string{"spec.ingressClassName: which controller handles it", "spec.rules[].http.paths[].backend.service", "spec.tls: certificates per host"},
		Pitfalls:  []string{"An Ingress pointing at a Service that does not exist is accepted without error."},
	},
	"ConfigMap": {
		Summary:   "Non-secret configuration as key/value pairs, used as environment variables or mounted as files.",
		KeyFields: []string{"data: the keys and values"},
		Pitfalls:  []string{"Env vars from a ConfigMap are read at container start only; mounted files update after a delay (except with subPath)."},
	},
	"Secret": {
		Summary:   "Like a ConfigMap, for sensitive data. Values are base64-encoded, not encrypted, unless encryption at rest is enabled on the cluster.",
		KeyFields: []string{"type: Opaque, kubernetes.io/tls, kubernetes.io/dockerconfigjson, ...", "data: base64-encoded values"},
		Pitfalls:  []string{"Anyone allowed to `get secrets` or to create pods in the namespace can read them."},
	},
	"PersistentVolumeClaim": {
		Summary:   "A request for storage. A StorageClass provisions a PersistentVolume for it; pods mount the claim, not the volume.",
		KeyFields: []string{"spec.storageClassName", "spec.accessModes: ReadWriteOnce means one node at a time", "status.phase: Pending until bound"},
		Pitfalls:  []string{"WaitForFirstConsumer classes stay Pending until a pod uses the claim: that is normal."},
	},
	"ServiceAccount": {
		Summary:   "The identity a pod uses to talk to the Kubernetes API. What it may do is defined by RoleBindings and ClusterRoleBindings.",
		KeyFields: []string{"automountServiceAccountToken: set to false if the app never calls the API"},
		Pitfalls:  []string{"Every pod without spec.serviceAccountName runs as `default`."},
	},
}

// Kind returns the explanation for a kind, or a generic one.
func Kind(kind string) KindInfo {
	info, ok := kinds[kind]
	if !ok {
		info = KindInfo{Summary: "No explanation yet. Try `kubectl explain` for the field documentation."}
	}
	info.Kind = kind
	info.Summary = i18n.Text(info.Summary)
	// New slices: the texts in kinds stay English.
	info.KeyFields = translateAll(info.KeyFields)
	info.Pitfalls = translateAll(info.Pitfalls)
	return info
}

func translateAll(texts []string) []string {
	out := make([]string, len(texts))
	for i, s := range texts {
		out[i] = i18n.Text(s)
	}
	return out
}

var resourceNames = map[string]string{
	"Deployment": "deployment", "ReplicaSet": "replicaset", "StatefulSet": "statefulset", "DaemonSet": "daemonset",
	"Pod": "pod", "Service": "service", "Ingress": "ingress", "ConfigMap": "configmap", "Secret": "secret",
	"PersistentVolumeClaim": "pvc", "ServiceAccount": "serviceaccount",
}

// Commands returns the kubectl commands that match what the details panel
// shows for one object.
func Commands(kind, namespace, name string) []Command {
	res, ok := resourceNames[kind]
	if !ok {
		res = kind
	}
	ref := fmt.Sprintf("%s %s -n %s", res, name, namespace)
	cmds := []Command{
		{"Show the object", "kubectl get " + ref + " -o yaml"},
		{"Describe, with events", "kubectl describe " + ref},
		{"Field documentation", "kubectl explain " + explainPath(kind, res)},
	}
	switch kind {
	case "Deployment", "StatefulSet", "DaemonSet":
		cmds = append(cmds,
			Command{"Rollout status", fmt.Sprintf("kubectl rollout status %s/%s -n %s", res, name, namespace)},
			Command{"Rollout history", fmt.Sprintf("kubectl rollout history %s/%s -n %s", res, name, namespace)},
		)
		if kind != "DaemonSet" {
			cmds = append(cmds, Command{"Scale (dry-run first)", fmt.Sprintf("kubectl scale %s/%s -n %s --replicas=3 --dry-run=server", res, name, namespace)})
		}
	case "Pod":
		cmds = append(cmds,
			Command{"Logs", fmt.Sprintf("kubectl logs %s -n %s --all-containers", name, namespace)},
			Command{"Logs of the previous run", fmt.Sprintf("kubectl logs %s -n %s --previous", name, namespace)},
			Command{"Who owns this pod", fmt.Sprintf("kubectl get pod %s -n %s -o jsonpath='{.metadata.ownerReferences}'", name, namespace)},
		)
	case "Service":
		cmds = append(cmds,
			Command{"Which pods receive traffic", fmt.Sprintf("kubectl get endpointslices -n %s -l kubernetes.io/service-name=%s", namespace, name)},
			Command{"Test it locally", fmt.Sprintf("kubectl port-forward service/%s -n %s 8080:<port>", name, namespace)},
		)
	case "ServiceAccount":
		cmds = append(cmds, Command{"What may it do", fmt.Sprintf("kubectl auth can-i --list --as=system:serviceaccount:%s:%s -n %s", namespace, name, namespace)})
	case "Secret":
		cmds[0] = Command{"Show metadata (values are base64, handle with care)", "kubectl get " + ref + " -o jsonpath='{.metadata}'"}
	}
	for i := range cmds {
		cmds[i].Label = i18n.Text(cmds[i].Label)
	}
	return cmds
}

// explainPath points `kubectl explain` at the part of the object that holds
// its configuration: most kinds have a spec, these do not.
func explainPath(kind, res string) string {
	switch kind {
	case "ConfigMap", "Secret", "ServiceAccount":
		return res
	}
	return res + ".spec"
}
