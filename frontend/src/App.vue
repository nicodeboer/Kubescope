<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Connect, Contexts, Graph } from '../wailsjs/go/main/App'
import { EventsOff, EventsOn } from '../wailsjs/runtime/runtime'
import type { graph, kube } from '../wailsjs/go/models'
import GraphView from './components/GraphView.vue'
import type { Highlight } from './lib/chain'
import DetailsPanel from './components/DetailsPanel.vue'
import { kindStyle } from './lib/kinds'

const contexts = ref<kube.ContextInfo[]>([])
const context = ref('')
const namespaces = ref<string[]>([])
const namespace = ref('')
const g = ref<graph.Graph | null>(null)
const version = ref(0)
const loading = ref(false)
const error = ref('')
const selectedNode = ref<graph.Node | null>(null)
const selectedEdge = ref<graph.Edge | null>(null)
// ServiceAccounts are on almost every pod; hidden by default to keep the graph readable.
const hiddenKinds = ref<string[]>(['ServiceAccount'])
const highlight = ref<Highlight>('chain')

// Resizable details panel; the width is remembered between sessions.
const panelWidth = ref(Number(localStorage.getItem('kubescope.panelWidth')) || 400)
function startResize(down: MouseEvent) {
  const startX = down.clientX
  const startW = panelWidth.value
  const move = (e: MouseEvent) => {
    const max = Math.max(320, window.innerWidth * 0.7)
    panelWidth.value = Math.min(max, Math.max(320, startW + startX - e.clientX))
  }
  const up = () => {
    window.removeEventListener('mousemove', move)
    window.removeEventListener('mouseup', up)
    document.body.style.cursor = ''
    localStorage.setItem('kubescope.panelWidth', String(panelWidth.value))
  }
  document.body.style.cursor = 'col-resize'
  window.addEventListener('mousemove', move)
  window.addEventListener('mouseup', up)
}

const nodesById = computed(() => new Map((g.value?.nodes ?? []).map((n) => [n.id, n])))
const problems = computed(() => (g.value?.nodes ?? []).filter((n) => n.missing || n.warnings?.length).length)

async function connect() {
  if (!context.value) return
  loading.value = true
  error.value = ''
  g.value = null
  try {
    const res = await Connect(context.value)
    namespaces.value = res.namespaces
    const preferred = contexts.value.find((c) => c.name === context.value)?.namespace
    namespace.value = [preferred, 'default', res.namespaces[0]].find((n) => n && res.namespaces.includes(n)) ?? ''
    await refresh()
  } catch (e) {
    error.value = String(e)
  } finally {
    loading.value = false
  }
}

async function refresh() {
  if (!namespace.value) return
  try {
    g.value = await Graph(namespace.value)
    version.value++
    // Keep the selection pointing at fresh data (status, warnings).
    if (selectedNode.value) selectedNode.value = nodesById.value.get(selectedNode.value.id) ?? null
  } catch (e) {
    error.value = String(e)
  }
}

function changeNamespace() {
  selectedNode.value = null
  selectedEdge.value = null
  refresh()
}

function toggleKind(kind: string) {
  const i = hiddenKinds.value.indexOf(kind)
  i === -1 ? hiddenKinds.value.push(kind) : hiddenKinds.value.splice(i, 1)
}

onMounted(async () => {
  try {
    contexts.value = await Contexts()
    context.value = contexts.value.find((c) => c.current)?.name ?? contexts.value[0]?.name ?? ''
    if (context.value) await connect()
  } catch (e) {
    error.value = `No kubeconfig found: ${e}`
  }
  EventsOn('graph:changed', refresh)
})
onUnmounted(() => EventsOff('graph:changed'))
</script>

<template>
  <div class="app">
    <header>
      <strong class="logo">Kubescope</strong>
      <label>Context
        <select v-model="context" @change="connect">
          <option v-for="c in contexts" :key="c.name" :value="c.name">{{ c.name }}</option>
        </select>
      </label>
      <label>Namespace
        <select v-model="namespace" :disabled="!namespaces.length" @change="changeNamespace">
          <option v-for="n in namespaces" :key="n" :value="n">{{ n }}</option>
        </select>
      </label>
      <span class="readonly" title="Kubescope does not change anything in the cluster yet">read-only</span>
      <span v-if="problems" class="problems">{{ problems }} problem{{ problems > 1 ? 's' : '' }}</span>
      <span v-if="loading" class="muted">connecting…</span>
      <div class="segmented" title="What lights up when you select something">
        <button :class="{ on: highlight === 'chain' }" title="Everything the object is part of: from Ingress to ConfigMap" @click="highlight = 'chain'">Whole chain</button>
        <button :class="{ on: highlight === 'direct' }" title="Only objects one step away" @click="highlight = 'direct'">Direct</button>
      </div>
      <div class="kinds">
        <button v-for="(s, kind) in kindStyle" :key="kind" class="chip" :class="{ off: hiddenKinds.includes(kind) }"
          :style="{ '--c': s.color }" :title="kind" @click="toggleKind(kind)">{{ s.short }}</button>
      </div>
    </header>

    <div v-if="error" class="error">{{ error }}</div>

    <main :style="{ gridTemplateColumns: `1fr 5px ${panelWidth}px` }">
      <div class="canvas">
        <GraphView :graph="g" :selected-id="selectedNode?.id ?? null" :hidden-kinds="hiddenKinds" :highlight="highlight"
          @select-node="(n) => { selectedNode = n; selectedEdge = null }"
          @select-edge="(e) => { selectedEdge = e; selectedNode = null }"
          @clear="selectedNode = null; selectedEdge = null" />
        <p v-if="g && !g.nodes.length" class="empty">This namespace is empty.</p>
      </div>
      <div class="divider" title="Drag to resize" @mousedown.prevent="startResize" />
      <DetailsPanel :node="selectedNode" :edge="selectedEdge" :nodes-by-id="nodesById" :version="version" />
    </main>
  </div>
</template>

<style scoped>
.app { display: flex; flex-direction: column; height: 100vh; }
header { display: flex; align-items: center; gap: 14px; padding: 10px 16px; border-bottom: 1px solid var(--border); background: var(--panel); flex-wrap: wrap; }
.logo { color: var(--accent); font-size: 16px; }
label { display: flex; align-items: center; gap: 6px; color: var(--muted); }
.readonly { font-size: 12px; color: var(--ok); border: 1px solid var(--ok); border-radius: 999px; padding: 2px 8px; }
.problems { font-size: 12px; color: var(--error); border: 1px solid var(--error); border-radius: 999px; padding: 2px 8px; }
.muted { color: var(--muted); }
.segmented { margin-left: auto; display: flex; }
.segmented button { border-radius: 0; font-size: 12px; padding: 4px 10px; color: var(--muted); }
.segmented button:first-child { border-radius: 6px 0 0 6px; }
.segmented button:last-child { border-radius: 0 6px 6px 0; border-left: none; }
.segmented button.on { color: var(--text); background: var(--border); }
.kinds { display: flex; gap: 4px; }
.chip { padding: 2px 7px; font-size: 11px; font-weight: 700; color: var(--c); border-color: var(--c); }
.chip.off { opacity: 0.35; border-color: var(--border); }
.error { padding: 8px 16px; color: var(--error); background: rgba(248, 113, 113, 0.08); border-bottom: 1px solid var(--border); white-space: pre-wrap; }
main { flex: 1; display: grid; min-height: 0; }
.divider { cursor: col-resize; background: var(--border); opacity: 0.4; }
.divider:hover { opacity: 1; background: var(--accent); }
.canvas { position: relative; min-width: 0; }
.empty { position: absolute; inset: 0; display: grid; place-items: center; color: var(--muted); pointer-events: none; }
</style>
