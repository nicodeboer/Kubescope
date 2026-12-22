<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref } from 'vue'
import { Activity, ClearActivity } from '../../wailsjs/go/main/App'
import { EventsOff, EventsOn } from '../../wailsjs/runtime/runtime'
import type { kube } from '../../wailsjs/go/models'
import { ClipboardSetText } from '../../wailsjs/runtime/runtime'
import { t } from '../lib/i18n'
import { activityLine } from '../lib/activity'

const emit = defineEmits<{ close: [] }>()

const entries = ref<kube.ActivityEntry[]>([])
const openIds = ref<number[]>([])
const list = ref<HTMLElement | null>(null)

function upsert(e: kube.ActivityEntry) {
  const i = entries.value.findIndex((x) => x.id === e.id)
  if (i === -1) entries.value.push(e)
  else entries.value[i] = e
}

// Follow the newest entry only when the user is already at the bottom.
function onNew(e: kube.ActivityEntry) {
  const el = list.value
  const atBottom = !el || el.scrollHeight - el.scrollTop - el.clientHeight < 40
  upsert(e)
  if (atBottom) {
    nextTick(() => {
      if (list.value) list.value.scrollTop = list.value.scrollHeight
    })
  }
}

function toggle(id: number) {
  const i = openIds.value.indexOf(id)
  i === -1 ? openIds.value.push(id) : openIds.value.splice(i, 1)
}

function time(t: string) {
  return new Date(t).toLocaleTimeString()
}

const copiedId = ref(0)
async function copy(e: kube.ActivityEntry) {
  await ClipboardSetText(activityLine(e, time(e.time)))
  copiedId.value = e.id
  setTimeout(() => (copiedId.value = 0), 1200)
}

async function clear() {
  await ClearActivity()
  entries.value = []
  openIds.value = []
}

onMounted(async () => {
  EventsOn('activity', (e: kube.ActivityEntry) => onNew(e))
  for (const e of await Activity()) upsert(e)
  await nextTick()
  if (list.value) list.value.scrollTop = list.value.scrollHeight
})
onUnmounted(() => EventsOff('activity'))
</script>

<template>
  <section class="cmdlog">
    <div class="bar">
      <strong>{{ t('kubectl activity') }}</strong>
      <span class="muted">{{ t('Every action Kubescope takes, with the kubectl command that does the same') }}</span>
      <button class="small" :disabled="!entries.length" @click="clear">{{ t('Clear') }}</button>
      <button class="small" :title="t('Close')" @click="emit('close')">×</button>
    </div>
    <div ref="list" class="list">
      <p v-if="!entries.length" class="muted empty">{{ t('Nothing yet. Connect to a cluster or open an object to see the commands here.') }}</p>
      <div v-for="e in entries" :key="e.id" class="row" :class="{ fail: !e.ok }">
        <div class="line">
        <button class="head" :title="e.output ? t('Show or hide the output') : ''" @click="e.output && toggle(e.id)">
          <span class="time">{{ time(e.time) }}</span>
          <span class="status">{{ e.ok ? 'ok' : t('error') }}</span>
          <code class="cmd">{{ e.command }}</code>
          <span class="summary">{{ e.summary }}</span>
          <span v-if="e.count > 1" class="count">×{{ e.count }}</span>
          <span class="dur">{{ e.durationMs }} ms</span>
        </button>
        <button class="copy" :class="{ done: copiedId === e.id }" :title="copiedId === e.id ? t('Copied ✓') : t('Copy this line')"
          :aria-label="copiedId === e.id ? t('Copied ✓') : t('Copy this line')" @click="copy(e)">
          <svg v-if="copiedId === e.id" viewBox="0 0 24 24" aria-hidden="true"><path d="M20 6 9 17l-5-5" /></svg>
          <svg v-else viewBox="0 0 24 24" aria-hidden="true"><rect x="9" y="9" width="12" height="12" rx="2" /><path d="M5 15H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v1" /></svg>
        </button>
        </div>
        <pre v-if="openIds.includes(e.id) && e.output" class="output">{{ e.output }}</pre>
      </div>
    </div>
  </section>
</template>

<style scoped>
.cmdlog { display: flex; flex-direction: column; min-height: 0; background: var(--panel); }
.bar { display: flex; align-items: center; gap: 12px; padding: 6px 12px; border-bottom: 1px solid var(--border); }
.muted { color: var(--muted); }
.small { font-size: 12px; padding: 2px 8px; }
.list { flex: 1; overflow-y: auto; min-height: 0; font-family: ui-monospace, Menlo, monospace; font-size: 12px; }
.empty { padding: 12px; font-family: inherit; }
.row { border-bottom: 1px solid var(--border); }
.line { display: flex; align-items: center; }
.line:hover { background: var(--panel-2); }
.copy { flex: none; display: grid; place-items: center; margin-right: 8px; padding: 3px 5px; color: var(--muted); }
.copy:hover { color: var(--text); }
.copy.done { color: var(--ok); }
.copy svg { width: 13px; height: 13px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
.head { flex: 1; min-width: 0; display: flex; align-items: center; gap: 10px; padding: 5px 12px; border: none; border-radius: 0; background: none; color: var(--text); text-align: left; }
.time { color: var(--muted); white-space: nowrap; }
.status { font-weight: 700; color: var(--ok); white-space: nowrap; }
.row.fail .status { color: var(--error); }
.cmd { color: var(--accent); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 45%; }
.summary { color: var(--muted); flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.count { color: var(--muted); }
.dur { color: var(--muted); white-space: nowrap; }
.output { margin: 0; padding: 8px 12px 8px 28px; max-height: 220px; overflow: auto; background: var(--code-bg); color: var(--text); white-space: pre-wrap; }
</style>
