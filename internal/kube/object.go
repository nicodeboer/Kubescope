package kube

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/yaml"

	"kubescope/internal/i18n"
)

// apiVersions fills in TypeMeta, which objects from an informer cache lack.
var apiVersions = map[string]string{
	"Deployment": "apps/v1", "ReplicaSet": "apps/v1", "StatefulSet": "apps/v1", "DaemonSet": "apps/v1",
	"Pod": "v1", "Service": "v1", "ConfigMap": "v1", "Secret": "v1",
	"PersistentVolumeClaim": "v1", "ServiceAccount": "v1", "Ingress": "networking.k8s.io/v1",
}

// YAML returns the cached object as YAML, without managedFields, so the user
// sees what `kubectl get -o yaml` would show. Secrets are metadata only.
func (c *Cluster) YAML(kind, namespace, name string) (string, error) {
	obj, err := c.object(kind, namespace, name)
	if err != nil {
		return "", err
	}
	obj = obj.DeepCopyObject()
	if m, ok := obj.(metav1.Object); ok {
		m.SetManagedFields(nil)
	}
	obj.GetObjectKind().SetGroupVersionKind(schema.FromAPIVersionAndKind(apiVersions[kind], kind))
	out, err := yaml.Marshal(obj)
	if err != nil {
		return "", err
	}
	if kind == "Secret" {
		return i18n.T("# Only metadata: Kubescope never loads secret values.\n") + string(out), nil
	}
	return string(out), nil
}

func (c *Cluster) object(kind, ns, name string) (runtime.Object, error) {
	v, err := c.view(ns)
	if err != nil {
		return nil, err
	}
	if v.denied[kind] {
		return nil, i18n.Errorf("you have no list/watch rights on %s in namespace %q", kind, ns)
	}
	f := v.factory
	switch kind {
	case "Deployment":
		return f.Apps().V1().Deployments().Lister().Deployments(ns).Get(name)
	case "ReplicaSet":
		return f.Apps().V1().ReplicaSets().Lister().ReplicaSets(ns).Get(name)
	case "StatefulSet":
		return f.Apps().V1().StatefulSets().Lister().StatefulSets(ns).Get(name)
	case "DaemonSet":
		return f.Apps().V1().DaemonSets().Lister().DaemonSets(ns).Get(name)
	case "Pod":
		return f.Core().V1().Pods().Lister().Pods(ns).Get(name)
	case "Service":
		return f.Core().V1().Services().Lister().Services(ns).Get(name)
	case "Ingress":
		return f.Networking().V1().Ingresses().Lister().Ingresses(ns).Get(name)
	case "ConfigMap":
		return f.Core().V1().ConfigMaps().Lister().ConfigMaps(ns).Get(name)
	case "PersistentVolumeClaim":
		return f.Core().V1().PersistentVolumeClaims().Lister().PersistentVolumeClaims(ns).Get(name)
	case "ServiceAccount":
		return f.Core().V1().ServiceAccounts().Lister().ServiceAccounts(ns).Get(name)
	case "Secret":
		return v.meta.ForResource(secretsGVR).Lister().ByNamespace(ns).Get(name)
	}
	return nil, i18n.Errorf("unsupported kind %q", kind)
}
