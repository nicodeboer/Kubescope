<script setup lang="ts">
import { computed, nextTick, watch } from 'vue'
import { VueFlow, MarkerType, useVueFlow, type Edge, type Node } from '@vue-flow/core'
import { Background } from '@vue-flow/background'
import { Controls } from '@vue-flow/controls'
import { MiniMap } from '@vue-flow/minimap'
import type { graph } from '../../wailsjs/go/models'
import ResourceNode from './ResourceNode.vue'
import { layout } from '../lib/layout'
import { edgeStyle, styleFor } from '../lib/kinds'
import { chainOf, type Highlight } from '../lib/chain'
import { resolvedTheme } from '../lib/theme'
import { t } from '../lib/i18n'

const props = defineProps<{
  graph: graph.Graph | null
  selectedId: string | null
  hiddenKinds: string[]
  highlight: Highlight
}>()
const emit = defineEmits<{ selectNode: [node: graph.Node]; selectEdge: [edge: graph.Edge]; clear: [] }>()

const { fitView } = useVueFlow()

const visible = computed(() => {
  const g = props.graph
  if (!g) return { nodes: [] as graph.Node[], edges: [] as graph.Edge[] }
  const nodes = g.nodes.filter((n) => !props.hiddenKinds.includes(n.kind))
  const ids = new Set(nodes.map((n) => n.id))
  return { nodes, edges: g.edges.filter((e) => ids.has(e.source) && ids.has(e.target)) }
})

// What lights up when something is selected; everything else fades.
//  - chain:  the whole chain the object is part of (see lib/chain.ts).
//            Computed on the full graph, so hiding ReplicaSets does not
//            break the link from a Deployment to its pods.
//  - direct: only the objects one edge away.
const related = computed<Set<string> | null>(() => {
  const s = props.selectedId
  const g = props.graph
  if (!s || !g) return null
  if (props.highlight === 'chain') {
    const pods = new Set(g.nodes.filter((n) => n.kind === 'Pod').map((n) => n.id))
    return chainOf(s, g.edges, (id) => pods.has(id))
  }
  const set = new Set([s])
  g.edges.forEach((e) => {
    if (e.source === s) set.add(e.target)
    if (e.target === s) set.add(e.source)
  })
  return set
})

function edgeLit(e: graph.Edge): boolean {
  const r = related.value
  if (!r) return true
  if (props.highlight === 'direct') return e.source === props.selectedId || e.target === props.selectedId
  return r.has(e.source) && r.has(e.target)
}

const flowEdges = computed<Edge[]>(() =>
  visible.value.edges.map((e) => {
    const st = edgeStyle[e.type] ?? { color: '#94a3b8', label: e.type }
    const lit = edgeLit(e)
    const focus = lit && !!related.value
    return {
      id: e.id, source: e.source, target: e.target, data: e,
      label: t(st.label), labelBgStyle: { fill: 'var(--bg)' }, labelStyle: { fill: st.color, fontSize: '11px' },
      style: { stroke: st.color, strokeWidth: focus ? 2.4 : 1.6, strokeDasharray: st.dashed ? '5 4' : undefined, opacity: lit ? 1 : 0.12 },
      zIndex: focus ? 1 : 0,
      markerEnd: { type: MarkerType.ArrowClosed, color: st.color },
      animated: e.type === 'routes' || e.type === 'selects',
    }
  }),
)

const flowNodes = computed<Node[]>(() => {
  const nodes: Node[] = visible.value.nodes.map((n) => ({
    id: n.id, type: 'resource', data: n, position: { x: 0, y: 0 },
    selected: n.id === props.selectedId,
    style: { opacity: related.value && !related.value.has(n.id) ? 0.25 : 1, transition: 'opacity 150ms' },
  }))
  return layout(nodes, flowEdges.value)
})

// Refit only when the set of nodes changes, not on every status update.
const nodeKey = computed(() => visible.value.nodes.map((n) => n.id).join('|'))
watch(nodeKey, async () => {
  await nextTick()
  fitView({ padding: 0.15, duration: 200 })
})

function minimapColor(n: Node) {
  return styleFor((n.data as graph.Node).kind).color
}
</script>

<template>
  <VueFlow
    :nodes="flowNodes"
    :edges="flowEdges"
    :nodes-draggable="true"
    :nodes-connectable="false"
    :min-zoom="0.1"
    fit-view-on-init
    @node-click="({ node }) => emit('selectNode', node.data)"
    @edge-click="({ edge }) => emit('selectEdge', edge.data)"
    @pane-click="emit('clear')"
  >
    <template #node-resource="p">
      <ResourceNode :data="p.data" :selected="p.data.id === selectedId" />
    </template>
    <Background :pattern-color="resolvedTheme === 'light' ? '#cbd5e1' : '#1e293b'" :gap="20" />
    <Controls :show-interactive="false" />
    <MiniMap :node-color="minimapColor" :mask-color="resolvedTheme === 'light' ? 'rgba(241,245,249,0.6)' : 'rgba(15,23,42,0.6)'" class="minimap" pannable zoomable />
  </VueFlow>
</template>

<style>
.vue-flow__minimap.minimap { background: var(--code-bg); border: 1px solid var(--border); border-radius: 6px; }
.vue-flow .vue-flow__controls { box-shadow: none; border: 1px solid var(--border); border-radius: 6px; overflow: hidden; }
.vue-flow .vue-flow__controls .vue-flow__controls-button { background: var(--panel-2); border-bottom: 1px solid var(--border); }
.vue-flow .vue-flow__controls .vue-flow__controls-button svg { fill: var(--text); }
.vue-flow .vue-flow__controls .vue-flow__controls-button:hover { background: var(--border); }
</style>
