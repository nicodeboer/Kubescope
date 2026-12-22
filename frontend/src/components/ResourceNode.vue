<script setup lang="ts">
import { computed } from 'vue'
import { Handle, Position } from '@vue-flow/core'
import type { graph } from '../../wailsjs/go/models'
import { styleFor } from '../lib/kinds'
import { t } from '../lib/i18n'

const props = defineProps<{ data: graph.Node; selected?: boolean }>()

const style = computed(() => styleFor(props.data.kind))
const level = computed(() => {
  const w = props.data.warnings ?? []
  if (props.data.missing || w.some((x) => x.severity === 'error')) return 'error'
  if (w.length) return 'warning'
  return 'ok'
})
</script>

<template>
  <div class="node" :class="[level, { selected, missing: data.missing }]" :style="{ '--kind': style.color }">
    <Handle type="target" :position="Position.Left" />
    <span class="badge mono">{{ style.short }}</span>
    <div class="text">
      <div class="name" :title="data.name">{{ data.name }}</div>
      <div class="status">{{ data.missing ? t('does not exist') : data.status || data.kind }}</div>
    </div>
    <span v-if="level !== 'ok'" class="dot" :title="(data.warnings ?? []).map((w) => w.message).join('\n')">!</span>
    <Handle type="source" :position="Position.Right" />
  </div>
</template>

<style scoped>
.node {
  width: 230px; height: 64px; display: flex; align-items: center; gap: 10px;
  padding: 0 12px; border-radius: 10px; background: var(--panel);
  border: 1px solid var(--border); border-left: 4px solid var(--kind); color: var(--text);
}
.node.selected { box-shadow: 0 0 0 2px var(--accent); }
.node.missing { border-style: dashed; opacity: 0.85; }
.node.error { border-color: var(--error); border-left-color: var(--kind); }
.node.warning { border-color: var(--warning); border-left-color: var(--kind); }
.badge { font-size: 10px; font-weight: 700; color: var(--kind); min-width: 30px; }
.text { min-width: 0; flex: 1; }
.name { font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.status { color: var(--muted); font-size: 12px; }
.dot {
  width: 20px; height: 20px; border-radius: 50%; display: grid; place-items: center;
  font-weight: 700; font-size: 12px; color: var(--on-accent);
}
.error .dot { background: var(--error); }
.warning .dot { background: var(--warning); }
</style>
