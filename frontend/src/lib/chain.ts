// Which objects belong to the "chain" of a selected object.
//
// Following every edge in both directions would light up the whole
// namespace as soon as two pods share a ServiceAccount or Secret. Instead we
// follow the arrows:
//   - downstream from the selection (Deployment -> ReplicaSet -> Pod -> ConfigMap)
//   - upstream into the selection   (ConfigMap <- Pod <- ReplicaSet <- Deployment,
//                                     Pod <- Service <- Ingress)
//   - pods are the pivot: for every pod reached downstream we also walk its
//     upstream, so selecting a Deployment shows the Service and Ingress that
//     send traffic to its pods, and selecting an Ingress shows the
//     Deployment behind the pods.

/** What lights up on selection: the whole chain, or only direct neighbours. */
export type Highlight = 'chain' | 'direct'

export interface ChainEdge {
  source: string
  target: string
}

function reachable(start: string, next: Map<string, string[]>, into: Set<string>) {
  const stack = [start]
  while (stack.length) {
    for (const n of next.get(stack.pop()!) ?? []) {
      if (!into.has(n)) {
        into.add(n)
        stack.push(n)
      }
    }
  }
}

/** Returns the ids of all objects in the chain, including the selection. */
export function chainOf(selected: string, edges: ChainEdge[], isPivot: (id: string) => boolean): Set<string> {
  const down = new Map<string, string[]>()
  const up = new Map<string, string[]>()
  for (const e of edges) {
    down.set(e.source, [...(down.get(e.source) ?? []), e.target])
    up.set(e.target, [...(up.get(e.target) ?? []), e.source])
  }

  const downstream = new Set<string>()
  reachable(selected, down, downstream)

  const chain = new Set<string>([selected, ...downstream])
  reachable(selected, up, chain)
  for (const id of downstream) {
    if (isPivot(id)) reachable(id, up, chain)
  }
  return chain
}
