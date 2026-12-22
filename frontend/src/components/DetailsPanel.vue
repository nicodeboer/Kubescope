<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Details } from '../../wailsjs/go/main/App'
import { ClipboardSetText } from '../../wailsjs/runtime/runtime'
import { kube, type graph, type main } from '../../wailsjs/go/models'
import { PlanAction } from '../../wailsjs/go/main/App'
import { edgeStyle, styleFor } from '../lib/kinds'
import { t } from '../lib/i18n'
import LogsView from './LogsView.vue'
import ActionDialog from './ActionDialog.vue'

const props = defineProps<{
  node: graph.Node | null
  edge: graph.Edge | null
  nodesById: Map<string, graph.Node>
  version: number
  writesEnabled: boolean
}>()
const emit = defineEmits<{ applied: [summary: string] }>()

const details = ref<main.Details | null>(null)
// Which node `details` belongs to: while a new node loads, the old details
// must not be used (the log viewer would start on the wrong containers).
const detailsFor = ref('')
// Pods get an extra Logs tab. The choice sticks while clicking from pod to
// pod, so you can compare logs quickly.
const tab = ref<'overview' | 'logs'>('overview')
const hasLogs = computed(() => props.node?.kind === 'Pod' && !props.node.missing)
const error = ref('')
const copied = ref('')
const showYaml = ref(false)

async function load() {
  error.value = ''
  if (!props.node) { details.value = null; detailsFor.value = ''; return }
  const id = props.node.id
  try {
    const d = await Details(props.node.kind, props.node.namespace, props.node.name)
    if (props.node?.id !== id) return // selection moved on while loading
    details.value = d
    detailsFor.value = id
  } catch (e) {
    error.value = String(e)
  }
}
watch(() => props.node?.id, () => {
  showYaml.value = false
  if (!hasLogs.value) tab.value = 'overview'
  load()
}, { immediate: true })
// Keep events/YAML fresh while the cluster changes.
watch(() => props.version, load)

// Write actions: always planned (dry-run) first, applied from the dialog.
const replicas = ref(1)
const planning = ref('')
const actionError = ref('')
const pending = ref<{ action: kube.Action; plan: kube.Plan } | null>(null)

watch(() => props.node?.id, () => {
  actionError.value = ''
  const m = props.node?.status?.match(/\/(\d+)/) // "1/3 ready" -> desired 3
  replicas.value = m ? Number(m[1]) : 1
}, { immediate: true })

async function review(type: 'scale' | 'restart') {
  if (!props.node) return
  const action = kube.Action.createFrom({
    type, kind: props.node.kind, namespace: props.node.namespace, name: props.node.name, replicas: replicas.value,
  })
  planning.value = type
  actionError.value = ''
  try {
    pending.value = { action, plan: await PlanAction(action) }
  } catch (e) {
    actionError.value = String(e)
  } finally {
    planning.value = ''
  }
}

function applied(summary: string) {
  pending.value = null
  emit('applied', summary)
}

async function copy(text: string) {
  await ClipboardSetText(text)
  copied.value = text
  setTimeout(() => (copied.value = ''), 1200)
}

function label(id: string) {
  const n = props.nodesById.get(id)
  return n ? `${n.kind} ${n.name}` : id
}
</script>

<template>
  <aside class="panel">
    <template v-if="edge">
      <h2><span :style="{ color: edgeStyle[edge.type]?.color }">{{ t(edgeStyle[edge.type]?.label ?? edge.type) }}</span></h2>
      <p class="mono">{{ label(edge.source) }} → {{ label(edge.target) }}</p>
      <h3>{{ t('Why are these related?') }}</h3>
      <ul><li v-for="r in edge.reason.split('; ')" :key="r" class="mono">{{ r }}</li></ul>
    </template>

    <template v-else-if="node">
      <div class="title">
        <span class="kind" :style="{ color: styleFor(node.kind).color }">{{ node.kind }}</span>
        <h2>{{ node.name }}</h2>
        <div class="muted">{{ node.missing ? t('Referenced, but does not exist') : node.status }}</div>
      </div>

      <nav v-if="hasLogs" class="tabs">
        <button :class="{ on: tab === 'overview' }" @click="tab = 'overview'">{{ t('Overview') }}</button>
        <button :class="{ on: tab === 'logs' }" @click="tab = 'logs'">{{ t('Logs') }}</button>
      </nav>

      <div v-if="hasLogs && tab === 'logs'" class="logs-wrap">
        <LogsView v-if="details && detailsFor === node.id" :namespace="node.namespace" :pod="node.name" :containers="details.containers" />
      </div>

      <template v-else>

      <section v-if="node.warnings?.length">
        <h3>{{ t('What looks wrong') }}</h3>
        <div v-for="w in node.warnings" :key="w.message" class="warning" :class="w.severity">
          <div>{{ w.message }}</div>
          <div v-if="w.hint" class="hint">{{ w.hint }}</div>
        </div>
      </section>

      <p v-if="error" class="warning error">{{ error }}</p>

      <template v-if="details">
        <section v-if="details.actions.length && !node.missing" class="actions">
          <h3>{{ t('Change') }}</h3>
          <p v-if="!writesEnabled" class="muted">{{ t('Read-only. Enable writes in the header to scale or restart.') }}</p>
          <template v-else>
            <div v-if="details.actions.includes('scale')" class="row">
              <label>{{ t('Replicas') }} <input v-model.number="replicas" type="number" min="0" max="100" /></label>
              <button :disabled="!!planning" @click="review('scale')">{{ planning === 'scale' ? 'Dry-run…' : t('Review scale…') }}</button>
            </div>
            <div v-if="details.actions.includes('restart')" class="row">
              <span class="muted">{{ t('Replace all pods, one by one') }}</span>
              <button :disabled="!!planning" @click="review('restart')">{{ planning === 'restart' ? 'Dry-run…' : t('Review restart…') }}</button>
            </div>
            <p class="muted small">{{ t('Every change is dry-run on the API server first: you see the diff and the kubectl command before anything happens.') }}</p>
          </template>
          <p v-if="actionError" class="warning error">{{ actionError }}</p>
        </section>

        <section>
          <h3>{{ t('What is a {kind}?', { kind: node.kind }) }}</h3>
          <p>{{ details.info.summary }}</p>
          <template v-if="details.info.keyFields.length">
            <h4>{{ t('Fields that matter') }}</h4>
            <ul><li v-for="f in details.info.keyFields" :key="f">{{ f }}</li></ul>
          </template>
          <template v-if="details.info.pitfalls.length">
            <h4>{{ t('Common pitfalls') }}</h4>
            <ul><li v-for="f in details.info.pitfalls" :key="f">{{ f }}</li></ul>
          </template>
        </section>

        <section v-if="node.labels && Object.keys(node.labels).length">
          <h3>{{ t('Labels') }}</h3>
          <div class="labels"><code v-for="(v, k) in node.labels" :key="k">{{ k }}={{ v }}</code></div>
        </section>

        <section>
          <h3>{{ t('Do it yourself with kubectl') }}</h3>
          <div v-for="c in details.commands" :key="c.command" class="cmd">
            <div class="muted">{{ c.label }}</div>
            <button class="mono" :title="t('Copy')" @click="copy(c.command)">
              {{ copied === c.command ? t('Copied ✓') : c.command }}
            </button>
          </div>
        </section>

        <section v-if="!node.missing">
          <h3>{{ t('Events') }}</h3>
          <p v-if="!details.events.length" class="muted">{{ t('No recent events (events are kept for about an hour).') }}</p>
          <div v-for="(e, i) in details.events" :key="i" class="event" :class="{ bad: e.type === 'Warning' }">
            <strong>{{ e.reason }}</strong> <span class="muted">×{{ e.count }} · {{ t('{age} ago', { age: e.age }) }}</span>
            <div>{{ e.message }}</div>
          </div>
        </section>

        <section v-if="details.yaml">
          <h3><button @click="showYaml = !showYaml">{{ showYaml ? t('Hide YAML') : t('Show YAML') }}</button></h3>
          <pre v-if="showYaml">{{ details.yaml }}</pre>
        </section>
      </template>
      </template>
    </template>

    <template v-else>
      <h2>{{ t('Select something') }}</h2>
      <p class="muted">{{ t('Click a resource to see what it is, what it is connected to and how to inspect it with kubectl. Click a line to see why two resources are related.') }}</p>
      <p class="muted">{{ t('A red border means something is wrong; a dashed box is referenced but does not exist.') }}</p>
    </template>
    <ActionDialog v-if="pending" :action="pending.action" :plan="pending.plan" @close="pending = null" @applied="applied" />
  </aside>
</template>

<style scoped>
.panel { height: 100%; min-width: 0; overflow-y: auto; display: flex; flex-direction: column; padding: 16px 18px; background: var(--panel); }
h2 { margin: 2px 0 4px; font-size: 18px; word-break: break-all; }
h3 { margin: 18px 0 6px; font-size: 13px; text-transform: uppercase; letter-spacing: 0.04em; color: var(--muted); }
h4 { margin: 10px 0 4px; font-size: 13px; }
p, li { line-height: 1.5; }
ul { padding-left: 18px; margin: 4px 0; }
.kind { font-size: 12px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.05em; }
.muted { color: var(--muted); }
.warning { padding: 8px 10px; border-radius: 6px; margin-bottom: 6px; border: 1px solid var(--warning); background: var(--warning-bg); }
.warning.error { border-color: var(--error); background: var(--error-bg); }
.hint { margin-top: 4px; color: var(--muted); font-size: 12px; }
.labels { display: flex; flex-wrap: wrap; gap: 6px; }
.labels code { background: var(--panel-2); padding: 2px 6px; border-radius: 4px; }
.cmd { margin-bottom: 8px; }
.cmd button { width: 100%; text-align: left; white-space: pre-wrap; word-break: break-all; margin-top: 2px; }
.event { padding: 6px 0; border-bottom: 1px solid var(--border); }
.event.bad strong { color: var(--warning); }
section, .title, .tabs, h2, p, ul { flex-shrink: 0; }
.tabs { display: flex; gap: 4px; margin: 12px 0 4px; border-bottom: 1px solid var(--border); }
.tabs button { border: none; border-bottom: 2px solid transparent; border-radius: 0; background: none; color: var(--muted); padding: 6px 10px; }
.tabs button.on { color: var(--text); border-bottom-color: var(--accent); }
.logs-wrap { flex: 1; min-height: 0; padding-top: 8px; }
section.actions .row { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 8px; }
section.actions input { width: 70px; margin-left: 6px; font: inherit; color: var(--text); background: var(--panel-2); border: 1px solid var(--border); border-radius: 6px; padding: 5px 8px; }
section.actions label { color: var(--muted); }
.small { font-size: 12px; }
pre { background: var(--code-bg); padding: 10px; border-radius: 6px; overflow-x: auto; }
</style>
