<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Connect, Contexts, Graph, SetLanguage, SetWritesEnabled } from '../wailsjs/go/main/App'
import { EventsOff, EventsOn } from '../wailsjs/runtime/runtime'
import type { graph, kube } from '../wailsjs/go/models'
import GraphView from './components/GraphView.vue'
import type { Highlight } from './lib/chain'
import DetailsPanel from './components/DetailsPanel.vue'
import LegendPanel from './components/LegendPanel.vue'
import CommandLog from './components/CommandLog.vue'
import { kindStyle } from './lib/kinds'
import { themePref } from './lib/theme'
import { language, languages, t } from './lib/i18n'

const contexts = ref<kube.ContextInfo[]>([])
const context = ref('')
const namespaces = ref<string[]>([])
const namespace = ref('')
// Without the right to list namespaces the user types one; it is remembered per context.
const connected = ref(false)
const canListNamespaces = ref(true)
const namespaceKey = () => `kubescope.namespace.${context.value}`
const g = ref<graph.Graph | null>(null)
const version = ref(0)
const loading = ref(false)
const error = ref('')
const selectedNode = ref<graph.Node | null>(null)
const selectedEdge = ref<graph.Edge | null>(null)
// ServiceAccounts are on almost every pod; hidden by default to keep the graph readable.
const hiddenKinds = ref<string[]>(['ServiceAccount'])
const highlight = ref<Highlight>('chain')
const production = ref(false)
const writesEnabled = ref(false)
const toast = ref('')
const showLegend = ref(false)
const showCommands = ref(false)

async function toggleWrites() {
  try {
    await SetWritesEnabled(!writesEnabled.value)
    writesEnabled.value = !writesEnabled.value
  } catch (e) {
    error.value = String(e)
  }
}

function onApplied(summary: string) {
  toast.value = t('Applied: {summary}. Watch the graph follow the change.', { summary })
  setTimeout(() => (toast.value = ''), 6000)
}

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

// Resizable activity log; the height is remembered between sessions.
const logHeight = ref(Number(localStorage.getItem('kubescope.logHeight')) || 260)
function startLogResize(down: MouseEvent) {
  const startY = down.clientY
  const startH = logHeight.value
  const move = (e: MouseEvent) => {
    const max = Math.max(80, window.innerHeight - 200)
    logHeight.value = Math.min(max, Math.max(80, startH + startY - e.clientY))
  }
  const up = () => {
    window.removeEventListener('mousemove', move)
    window.removeEventListener('mouseup', up)
    document.body.style.cursor = ''
    localStorage.setItem('kubescope.logHeight', String(logHeight.value))
  }
  document.body.style.cursor = 'row-resize'
  window.addEventListener('mousemove', move)
  window.addEventListener('mouseup', up)
}

const nodesById = computed(() => new Map((g.value?.nodes ?? []).map((n) => [n.id, n])))
// Only hidden kinds (usually a ServiceAccount): explain the empty canvas.
const hiddenOnly = computed(() => {
  const nodes = g.value?.nodes ?? []
  return nodes.length && nodes.every((n) => hiddenKinds.value.includes(n.kind))
    ? [...new Set(nodes.map((n) => n.kind))].join(', ')
    : ''
})
const problems = computed(() => (g.value?.nodes ?? []).filter((n) => n.missing || n.warnings?.length).length)

async function connect() {
  if (!context.value) return
  loading.value = true
  error.value = ''
  g.value = null
  connected.value = false
  namespaces.value = []
  namespace.value = ''
  selectedNode.value = null
  selectedEdge.value = null
  try {
    const res = await Connect(context.value)
    namespaces.value = res.namespaces
    production.value = res.production
    writesEnabled.value = false // the backend resets this on every connect
    const preferred = contexts.value.find((c) => c.name === context.value)?.namespace
    connected.value = true
    canListNamespaces.value = res.canListNamespaces
    namespace.value = res.canListNamespaces
      ? [preferred, 'default', res.namespaces[0]].find((n) => n && res.namespaces.includes(n)) ?? ''
      : localStorage.getItem(namespaceKey()) || preferred || ''
    await refresh()
  } catch (e) {
    error.value = String(e)
  } finally {
    loading.value = false
  }
}

async function refresh() {
  const wanted = namespace.value
  if (!wanted) return
  try {
    const result = await Graph(wanted)
    if (wanted !== namespace.value) return // the user already moved on
    g.value = result
    error.value = ''
    version.value++
    // Keep the selection pointing at fresh data (status, warnings).
    if (selectedNode.value) selectedNode.value = nodesById.value.get(selectedNode.value.id) ?? null
  } catch (e) {
    if (wanted === namespace.value) error.value = String(e)
  }
}

async function changeNamespace() {
  selectedNode.value = null
  selectedEdge.value = null
  g.value = null
  error.value = ''
  namespace.value = namespace.value.trim()
  loading.value = true
  await refresh()
  loading.value = false
  if (!canListNamespaces.value && g.value) localStorage.setItem(namespaceKey(), namespace.value)
}

function toggleKind(kind: string) {
  const i = hiddenKinds.value.indexOf(kind)
  i === -1 ? hiddenKinds.value.push(kind) : hiddenKinds.value.splice(i, 1)
}

// The backend writes part of the texts (explanations, warnings), so tell it
// the language and fetch the current view again.
watch(language, async (l) => {
  await SetLanguage(l)
  await refresh()
})

onMounted(async () => {
  try {
    await SetLanguage(language.value)
    contexts.value = await Contexts()
    context.value = contexts.value.find((c) => c.current)?.name ?? contexts.value[0]?.name ?? ''
    if (context.value) await connect()
  } catch (e) {
    error.value = t('No kubeconfig found: {error}', { error: String(e) })
  }
  EventsOn('graph:changed', refresh)
})
onUnmounted(() => EventsOff('graph:changed'))
</script>

<template>
  <div class="app" :class="{ 'is-prod': production }">
    <header>
      <label>{{ t('Context') }}
        <select v-model="context" @change="connect">
          <option v-for="c in contexts" :key="c.name" :value="c.name">{{ c.name }}</option>
        </select>
      </label>
      <label>{{ t('Namespace') }}
        <input v-if="connected && !canListNamespaces" v-model.lazy="namespace" :placeholder="t('type a namespace')" spellcheck="false"
          :title="t('You have no rights to list namespaces: type the name and press Enter')" @change="changeNamespace" />
        <select v-else v-model="namespace" :disabled="!namespaces.length" @change="changeNamespace">
          <option v-for="n in namespaces" :key="n" :value="n">{{ n }}</option>
        </select>
      </label>
      <button class="mode" :class="{ writes: writesEnabled }" :disabled="!connected"
        :title="writesEnabled ? t('Click to go back to read-only') : t('Click to allow scale and restart (always with a dry-run first)')"
        @click="toggleWrites">{{ writesEnabled ? t('writes enabled') : t('read-only') }}</button>
      <span v-if="production" class="prod" :title="t('The context name looks like production: changes need extra confirmation')">{{ t('production') }}</span>
      <span v-if="problems" class="problems">{{ problems === 1 ? t('1 problem') : t('{n} problems', { n: problems }) }}</span>
      <span v-if="loading" class="muted">{{ t('loading…') }}</span>
      <button class="cmd-btn" :class="{ on: showCommands }" :title="t('Show the kubectl commands Kubescope runs and their results')" @click="showCommands = !showCommands">{{ t('kubectl activity') }}</button>
      <select v-model="language" class="language" :title="t('Language')" :aria-label="t('Language')">
        <option v-for="(name, code) in languages" :key="code" :value="code">{{ name }}</option>
      </select>
      <div class="theme" role="radiogroup" :aria-label="t('Colour theme')">
        <button role="radio" :aria-checked="themePref === 'system'" :class="{ on: themePref === 'system' }"
          :title="t('System theme (follows your system setting)')" @click="themePref = 'system'">
          <svg viewBox="0 0 24 24"><rect x="3" y="4" width="18" height="12" rx="2" /><path d="M8 20h8M12 16v4" /></svg>
        </button>
        <button role="radio" :aria-checked="themePref === 'light'" :class="{ on: themePref === 'light' }"
          :title="t('Light theme')" @click="themePref = 'light'">
          <svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41" /></svg>
        </button>
        <button role="radio" :aria-checked="themePref === 'dark'" :class="{ on: themePref === 'dark' }"
          :title="t('Dark theme')" @click="themePref = 'dark'">
          <svg viewBox="0 0 24 24"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" /></svg>
        </button>
      </div>
    </header>

    <div v-if="error" class="error">{{ error }}</div>
    <div v-else-if="connected && !canListNamespaces && !namespace" class="notice">{{ t('You have no rights to list namespaces in this cluster. Type a namespace above and press Enter.') }}</div>
    <div v-else-if="g?.unreadable.length" class="notice">{{ t('No read access in this namespace to: {kinds}. These are left out or shown as “no read access”.', { kinds: g.unreadable.join(', ') }) }}</div>

    <main :style="{ gridTemplateColumns: `1fr 5px ${panelWidth}px` }">
      <div class="canvas">
        <div class="canvas-tools">
          <div class="segmented" :title="t('What lights up when you select something')">
            <button :class="{ on: highlight === 'chain' }" :title="t('Everything the object is part of: from Ingress to ConfigMap')" @click="highlight = 'chain'">{{ t('Whole chain') }}</button>
            <button :class="{ on: highlight === 'direct' }" :title="t('Only objects one step away')" @click="highlight = 'direct'">{{ t('Direct') }}</button>
          </div>
          <div class="kinds">
            <button v-for="(s, kind) in kindStyle" :key="kind" class="chip" :class="{ off: hiddenKinds.includes(kind) }"
              :style="{ '--c': s.color }" :title="kind + ': ' + t(s.description)" @click="toggleKind(kind)">{{ s.short }}</button>
          </div>
          <button class="legend-btn" :title="t('Legend: what the objects, buttons and lines mean')" @click="showLegend = true">?</button>
        </div>
        <GraphView :graph="g" :selected-id="selectedNode?.id ?? null" :hidden-kinds="hiddenKinds" :highlight="highlight"
          @select-node="(n) => { selectedNode = n; selectedEdge = null }"
          @select-edge="(e) => { selectedEdge = e; selectedNode = null }"
          @clear="selectedNode = null; selectedEdge = null" />
        <p v-if="g && !g.nodes.length" class="empty">{{ t('This namespace is empty.') }}</p>
        <p v-else-if="hiddenOnly" class="empty">{{ t('Nothing to show: this namespace only has hidden kinds ({kinds}). Click a badge above to show them.', { kinds: hiddenOnly }) }}</p>
      </div>
      <div class="divider" :title="t('Drag to resize')" @mousedown.prevent="startResize" />
      <DetailsPanel :node="selectedNode" :edge="selectedEdge" :nodes-by-id="nodesById" :version="version" :writes-enabled="writesEnabled" @applied="onApplied" />
    </main>
    <div v-if="showCommands" class="hdivider" :title="t('Drag to resize')" @mousedown.prevent="startLogResize" />
    <CommandLog v-if="showCommands" class="cmdlog-panel" :style="{ height: logHeight + 'px' }" @close="showCommands = false" />
    <div v-if="toast" class="toast">{{ toast }}</div>
    <LegendPanel v-if="showLegend" @close="showLegend = false" />
  </div>
</template>

<style scoped>
.app { display: flex; flex-direction: column; height: 100vh; }
header { display: flex; align-items: center; gap: 14px; padding: 10px 16px; border-bottom: 1px solid var(--border); background: var(--panel); flex-wrap: wrap; }
label { display: flex; align-items: center; gap: 6px; color: var(--muted); }
.mode { font-size: 12px; color: var(--ok); border: 1px solid var(--ok); border-radius: 999px; padding: 2px 10px; background: none; }
.mode.writes { color: var(--on-accent); background: var(--warning); border-color: var(--warning); font-weight: 600; }
.prod { font-size: 12px; font-weight: 700; color: var(--on-accent); background: var(--error); border-radius: 999px; padding: 2px 8px; text-transform: uppercase; }
.app.is-prod header { box-shadow: inset 0 3px 0 var(--error); }
.toast { position: fixed; bottom: 18px; left: 50%; transform: translateX(-50%); background: var(--panel-2); border: 1px solid var(--ok); color: var(--text); padding: 10px 16px; border-radius: 8px; z-index: 50; }
.problems { font-size: 12px; color: var(--error); border: 1px solid var(--error); border-radius: 999px; padding: 2px 8px; }
.muted { color: var(--muted); }
.canvas-tools { position: absolute; top: 10px; left: 10px; right: 10px; z-index: 5; display: flex; gap: 10px; align-items: center; flex-wrap: wrap; pointer-events: none; }
.canvas-tools > * { pointer-events: auto; }
.segmented { display: flex; }
.segmented button { border-radius: 0; font-size: 12px; padding: 4px 10px; color: var(--muted); }
.segmented button:first-child { border-radius: 6px 0 0 6px; }
.segmented button:last-child { border-radius: 0 6px 6px 0; border-left: none; }
.segmented button.on { color: var(--text); background: var(--border); }
.kinds { background: var(--panel); border-radius: 6px; display: flex; gap: 4px; }
.chip { padding: 2px 7px; font-size: 11px; font-weight: 700; color: var(--c); border-color: var(--c); }
.chip.off { opacity: 0.35; border-color: var(--border); }
.legend-btn { font-size: 12px; font-weight: 700; padding: 2px 9px; }
.cmd-btn { font-size: 12px; padding: 2px 9px; }
.cmd-btn.on { background: var(--panel-2); color: var(--accent); }
.hdivider { flex: none; height: 5px; cursor: row-resize; background: var(--border); }
.hdivider:hover { background: var(--accent); }
.cmdlog-panel { flex: none; }
.language { margin-left: auto; font-size: 12px; padding: 3px 6px; }
.theme { display: flex; border: 1px solid var(--border); border-radius: 6px; overflow: hidden; }
.theme button { display: grid; place-items: center; padding: 4px 7px; border: none; border-radius: 0; background: none; color: var(--muted); }
.theme button + button { border-left: 1px solid var(--border); }
.theme button:hover { color: var(--text); }
.theme button.on { background: var(--panel-2); color: var(--accent); }
.theme svg { width: 15px; height: 15px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
.error { padding: 8px 16px; color: var(--error); background: var(--error-bg); border-bottom: 1px solid var(--border); white-space: pre-wrap; }
.notice { padding: 8px 16px; color: var(--muted); background: var(--panel-2); border-bottom: 1px solid var(--border); }
main { flex: 1; display: grid; min-height: 0; }
.divider { cursor: col-resize; background: var(--border); opacity: 0.4; }
.divider:hover { opacity: 1; background: var(--accent); }
.canvas { position: relative; min-width: 0; }
.empty { position: absolute; inset: 0; display: grid; place-items: center; color: var(--muted); pointer-events: none; }
</style>
