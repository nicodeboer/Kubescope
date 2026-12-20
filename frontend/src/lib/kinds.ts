// Visual identity per kind: colour + short badge, used by nodes and legend.
export const kindStyle: Record<string, { color: string; short: string; description: string }> = {
  Ingress: { color: '#a78bfa', short: 'ING', description: 'HTTP entry point from outside: host and path to a Service.' },
  Service: { color: '#38bdf8', short: 'SVC', description: 'Stable address that spreads traffic over the pods that match its label selector.' },
  Deployment: { color: '#34d399', short: 'DEP', description: 'Manages stateless pods through ReplicaSets (rollouts, scaling).' },
  StatefulSet: { color: '#34d399', short: 'STS', description: 'Pods with a stable name and their own storage (databases and similar).' },
  DaemonSet: { color: '#34d399', short: 'DS', description: 'Runs one pod on every node (logging, monitoring).' },
  ReplicaSet: { color: '#2dd4bf', short: 'RS', description: 'Keeps a fixed number of identical pods running; created by a Deployment.' },
  Pod: { color: '#fbbf24', short: 'POD', description: 'The running container(s).' },
  ConfigMap: { color: '#f472b6', short: 'CM', description: 'Configuration as environment variables or files.' },
  Secret: { color: '#fb7185', short: 'SEC', description: 'Sensitive data. Kubescope shows metadata only, never the values.' },
  PersistentVolumeClaim: { color: '#c084fc', short: 'PVC', description: 'Request for storage that a pod mounts.' },
  ServiceAccount: { color: '#94a3b8', short: 'SA', description: 'Identity a pod uses to talk to the API server. Hidden by default.' },
}

export const edgeStyle: Record<string, { color: string; label: string; description: string; dashed?: boolean }> = {
  owns: { color: '#34d399', label: 'owns', description: 'Parent and child, for example Deployment to ReplicaSet to Pod (ownerReferences).' },
  selects: { color: '#38bdf8', label: 'selects', description: 'A Service selector matches the labels of a pod.', dashed: true },
  routes: { color: '#a78bfa', label: 'routes', description: 'An Ingress rule sends HTTP traffic to a Service.' },
  mounts: { color: '#c084fc', label: 'mounts', description: 'A pod mounts a ConfigMap, Secret or PVC as a volume.', dashed: true },
  env: { color: '#f472b6', label: 'env', description: 'A pod reads a ConfigMap or Secret as environment variables.', dashed: true },
  identity: { color: '#64748b', label: 'runs as', description: 'The pod talks to the API server as this ServiceAccount.', dashed: true },
}

export function styleFor(kind: string) {
  return kindStyle[kind] ?? { color: '#94a3b8', short: kind.slice(0, 3).toUpperCase(), description: `Kubernetes object of kind ${kind}.` }
}
