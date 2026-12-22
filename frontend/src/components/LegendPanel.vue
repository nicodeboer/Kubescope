<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { edgeStyle, kindStyle } from '../lib/kinds'
import { t } from '../lib/i18n'

const emit = defineEmits<{ close: [] }>()

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}
onMounted(() => window.addEventListener('keydown', onKey))
onUnmounted(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <div class="legend-backdrop" @click.self="emit('close')">
    <section class="legend" role="dialog" :aria-label="t('Legend')">
      <header>
        <strong>{{ t('Legend') }}</strong>
        <button class="close" :title="t('Close (Esc)')" @click="emit('close')">×</button>
      </header>

      <h3>{{ t('Objects') }}</h3>
      <p class="hint">{{ t('Click a badge in the toolbar to hide that kind of object. Hidden kinds are dimmed; click again to show them. This only changes the view, nothing changes in the cluster.') }}</p>
      <ul class="rows">
        <li v-for="(s, kind) in kindStyle" :key="kind">
          <span class="badge" :style="{ '--c': s.color }">{{ s.short }}</span>
          <div>
            <strong>{{ kind }}</strong>
            <span class="desc">{{ t(s.description) }}</span>
          </div>
        </li>
      </ul>

      <h3>{{ t('Highlight') }}</h3>
      <ul class="rows">
        <li>
          <span class="badge plain">{{ t('Whole chain') }}</span>
          <div><span class="desc">{{ t('Everything the selected object is part of, from Ingress down to ConfigMap and Secret. Relationships are followed in their direction.') }}</span></div>
        </li>
        <li>
          <span class="badge plain">{{ t('Direct') }}</span>
          <div><span class="desc">{{ t('Only the objects one step away from the selected object.') }}</span></div>
        </li>
      </ul>
      <p class="hint">{{ t('The counter "problems" in the header always counts all objects, also the hidden ones.') }}</p>

      <h3>{{ t('Lines') }}</h3>
      <ul class="rows">
        <li v-for="(e, type) in edgeStyle" :key="type">
          <span class="line" :class="{ dashed: e.dashed }" :style="{ '--c': e.color }" />
          <div>
            <strong>{{ t(e.label) }}</strong>
            <span class="desc">{{ t(e.description) }}</span>
          </div>
        </li>
      </ul>
      <p class="hint">{{ t('Click a line to see why two objects are related.') }}</p>
    </section>
  </div>
</template>

<style scoped>
.legend-backdrop { position: fixed; inset: 0; background: var(--overlay); display: grid; place-items: center; z-index: 60; }
.legend { background: var(--panel); border: 1px solid var(--border); border-radius: 10px; padding: 14px 20px 18px; width: min(580px, 92vw); max-height: 85vh; overflow: auto; color: var(--text); font-size: 13px; }
.legend header { display: flex; align-items: center; justify-content: space-between; margin-bottom: 6px; font-size: 15px; }
.close { font-size: 18px; line-height: 1; padding: 2px 8px; }
h3 { font-size: 13px; margin: 14px 0 6px; color: var(--accent); }
.hint { color: var(--muted); margin: 6px 0; }
.rows { list-style: none; padding: 0; margin: 0; display: grid; gap: 8px; }
.rows li { display: flex; gap: 10px; align-items: flex-start; }
.rows strong { display: block; }
.desc { color: var(--muted); }
.badge { flex: 0 0 auto; min-width: 56px; text-align: center; font-size: 11px; font-weight: 700; color: var(--c); border: 1px solid var(--c); border-radius: 4px; padding: 2px 6px; }
.badge.plain { color: var(--text); border-color: var(--border); }
.line { flex: 0 0 auto; width: 44px; margin-top: 8px; border-top: 3px solid var(--c); }
.line.dashed { border-top-style: dashed; }
</style>
