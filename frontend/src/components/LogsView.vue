<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { StartLogs, StopLogs } from '../../wailsjs/go/main/App'
import { ClipboardSetText, EventsOff, EventsOn } from '../../wailsjs/runtime/runtime'
import { kube } from '../../wailsjs/go/models'
import { t } from '../lib/i18n'

// Payloads of the logs:lines / logs:end events (see app.go).
interface LogLines { stream: number; lines: string[] }
interface LogEnd { stream: number; error: string }

const MAX_LINES = 5000

const props = defineProps<{ namespace: string; pod: string; containers: string[] }>()

const container = ref('')
const previous = ref(false)
const follow = ref(true)
const filter = ref('')
const lines = ref<string[]>([])
const status = ref<'streaming' | 'ended' | 'error' | 'idle'>('idle')
const error = ref('')
const copied = ref(false)
const box = ref<HTMLElement | null>(null)
let stream = 0

const shown = computed(() => {
  const f = filter.value.trim().toLowerCase()
  return f ? lines.value.filter((l) => l.toLowerCase().includes(f)) : lines.value
})

const kubectl = computed(() => {
  const parts = ['kubectl logs', props.pod, '-n', props.namespace]
  if (props.containers.length > 1) parts.push('-c', container.value)
  parts.push(previous.value ? '--previous' : '-f', '--tail=500')
  return parts.join(' ')
})

function level(line: string) {
  if (/\b(error|err|fatal|panic|exception)\b/i.test(line)) return 'err'
  if (/\b(warn|warning)\b/i.test(line)) return 'warn'
  return ''
}

async function start() {
  lines.value = []
  error.value = ''
  status.value = 'streaming'
  try {
    stream = await StartLogs(kube.LogOptions.createFrom({
      namespace: props.namespace, pod: props.pod, container: container.value,
      previous: previous.value, tailLines: 500,
    }))
  } catch (e) {
    status.value = 'error'
    error.value = String(e)
  }
}

EventsOn('logs:lines', (p: LogLines) => {
  if (p.stream !== stream) return
  const next = lines.value.concat(p.lines)
  lines.value = next.length > MAX_LINES ? next.slice(next.length - MAX_LINES) : next
  if (follow.value) nextTick(() => box.value?.scrollTo({ top: box.value.scrollHeight }))
})
EventsOn('logs:end', (p: LogEnd) => {
  if (p.stream !== stream) return
  status.value = p.error ? 'error' : 'ended'
  error.value = p.error
})

// On a new pod, reset the choices first (synchronously), so the watcher
// below sees one combined change and starts exactly one stream.
// Default to the last container: init containers come first in the list
// but are rarely what you want to read.
watch(() => props.pod + '|' + props.containers.join(), () => {
  container.value = props.containers[props.containers.length - 1] ?? ''
  previous.value = false
}, { immediate: true, flush: 'sync' })

watch(() => [props.pod, container.value, previous.value], start, { immediate: true })

// Scrolling up pauses autoscroll; scrolling back to the bottom resumes it.
function onScroll() {
  const el = box.value
  if (el) follow.value = el.scrollHeight - el.scrollTop - el.clientHeight < 30
}

async function copyCmd() {
  await ClipboardSetText(kubectl.value)
  copied.value = true
  setTimeout(() => (copied.value = false), 1200)
}

onUnmounted(() => {
  stream = -1
  EventsOff('logs:lines', 'logs:end')
  StopLogs()
})
</script>

<template>
  <div class="logs">
    <div class="bar">
      <select v-if="containers.length > 1" v-model="container" :title="t('Container')">
        <option v-for="c in containers" :key="c" :value="c">{{ c }}</option>
      </select>
      <label :title="t('Logs of the run before the last restart (kubectl logs --previous)')">
        <input v-model="previous" type="checkbox" /> {{ t('previous run') }}
      </label>
      <input v-model="filter" class="filter" :placeholder="t('filter…')" />
    </div>
    <button class="cmd mono" :title="t('Copy')" @click="copyCmd">{{ copied ? t('Copied ✓') : kubectl }}</button>

    <div ref="box" class="out mono" @scroll="onScroll">
      <div v-for="(l, i) in shown" :key="i" :class="level(l)">{{ l || ' ' }}</div>
      <div v-if="!lines.length && status === 'streaming'" class="muted">{{ t('Waiting for log lines…') }}</div>
      <div v-if="!lines.length && status === 'ended'" class="muted">{{ t('No log lines.') }}</div>
    </div>

    <div class="foot">
      <span v-if="status === 'streaming' && !previous" class="live">{{ t('● live') }}</span>
      <span v-else-if="status === 'ended'" class="muted">{{ t('stream ended') }}</span>
      <span v-if="error" class="error-text" :title="error">{{ error }}</span>
      <span class="muted right">{{ t('{n} lines', { n: filter ? `${shown.length} / ${lines.length}` : shown.length }) }}</span>
      <button v-if="!follow" @click="follow = true; box?.scrollTo({ top: box.scrollHeight })">{{ t('↓ follow') }}</button>
      <button v-if="status !== 'streaming'" @click="start">{{ t('reload') }}</button>
    </div>
  </div>
</template>

<style scoped>
.logs { display: flex; flex-direction: column; gap: 8px; height: 100%; min-height: 0; }
.bar { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.bar label { color: var(--muted); font-size: 12px; display: flex; align-items: center; gap: 4px; }
.filter { flex: 1; min-width: 80px; font: inherit; color: var(--text); background: var(--panel-2); border: 1px solid var(--border); border-radius: 6px; padding: 5px 8px; }
.cmd { text-align: left; white-space: pre-wrap; word-break: break-all; }
.out { flex: 1; min-height: 200px; overflow: auto; background: var(--code-bg); border-radius: 6px; padding: 8px; line-height: 1.45; white-space: pre; }
.out > div { width: max-content; min-width: 100%; }
.out .err { color: var(--error); }
.out .warn { color: var(--warning); }
.foot { display: flex; gap: 8px; align-items: center; font-size: 12px; }
.foot button { padding: 2px 8px; font-size: 12px; }
.right { margin-left: auto; }
.live { color: var(--ok); }
.muted { color: var(--muted); }
.error-text { color: var(--error); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 60%; }
</style>
