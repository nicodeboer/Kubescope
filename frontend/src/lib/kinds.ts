// Visual identity per kind: colour + short badge, used by nodes and legend.
export const kindStyle: Record<string, { color: string; short: string }> = {
  Ingress: { color: '#a78bfa', short: 'ING' },
  Service: { color: '#38bdf8', short: 'SVC' },
  Deployment: { color: '#34d399', short: 'DEP' },
  StatefulSet: { color: '#34d399', short: 'STS' },
  DaemonSet: { color: '#34d399', short: 'DS' },
  ReplicaSet: { color: '#2dd4bf', short: 'RS' },
  Pod: { color: '#fbbf24', short: 'POD' },
  ConfigMap: { color: '#f472b6', short: 'CM' },
  Secret: { color: '#fb7185', short: 'SEC' },
  PersistentVolumeClaim: { color: '#c084fc', short: 'PVC' },
  ServiceAccount: { color: '#94a3b8', short: 'SA' },
}

export const edgeStyle: Record<string, { color: string; label: string; dashed?: boolean }> = {
  owns: { color: '#34d399', label: 'owns' },
  selects: { color: '#38bdf8', label: 'selects', dashed: true },
  routes: { color: '#a78bfa', label: 'routes' },
  mounts: { color: '#c084fc', label: 'mounts', dashed: true },
  env: { color: '#f472b6', label: 'env', dashed: true },
  identity: { color: '#64748b', label: 'runs as', dashed: true },
}

export function styleFor(kind: string) {
  return kindStyle[kind] ?? { color: '#94a3b8', short: kind.slice(0, 3).toUpperCase() }
}
