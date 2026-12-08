import dagre from '@dagrejs/dagre'
import type { Edge, Node } from '@vue-flow/core'

export const NODE_WIDTH = 230
export const NODE_HEIGHT = 64

// Left-to-right layout: Ingress -> Service -> Pod, Deployment -> ReplicaSet -> Pod,
// Pod -> ConfigMap/Secret/PVC/ServiceAccount.
export function layout(nodes: Node[], edges: Edge[]): Node[] {
  const g = new dagre.graphlib.Graph()
  g.setGraph({ rankdir: 'LR', nodesep: 24, ranksep: 90, marginx: 20, marginy: 20 })
  g.setDefaultEdgeLabel(() => ({}))
  nodes.forEach((n) => g.setNode(n.id, { width: NODE_WIDTH, height: NODE_HEIGHT }))
  edges.forEach((e) => g.setEdge(e.source, e.target))
  dagre.layout(g)
  return nodes.map((n) => {
    const p = g.node(n.id)
    return { ...n, position: { x: p.x - NODE_WIDTH / 2, y: p.y - NODE_HEIGHT / 2 } }
  })
}
