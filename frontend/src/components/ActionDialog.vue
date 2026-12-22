<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ApplyPlan, PlanAction } from '../../wailsjs/go/main/App'
import { ClipboardSetText } from '../../wailsjs/runtime/runtime'
import { kube } from '../../wailsjs/go/models'
import { t } from '../lib/i18n'

const props = defineProps<{ action: kube.Action; plan: kube.Plan }>()
const emit = defineEmits<{ close: []; applied: [summary: string] }>()

const plan = ref(props.plan)
const typed = ref('')
const busy = ref(false)
const error = ref('')
const copied = ref(false)

// On a production-looking context the user types the object name: a
// deliberate pause instead of a reflex click.
const canApply = computed(() => !busy.value && (!plan.value.production || typed.value === props.action.name))

const diffLines = computed(() =>
  plan.value.diff.replace(/\n$/, '').split('\n').map((l) => ({
    text: l,
    cls: l.startsWith('+++') || l.startsWith('---') ? 'file' : l.startsWith('@@') ? 'hunk' : l.startsWith('+') ? 'add' : l.startsWith('-') ? 'del' : '',
  })),
)

async function apply() {
  busy.value = true
  error.value = ''
  try {
    await ApplyPlan(plan.value.planId)
    emit('applied', plan.value.summary)
  } catch (e) {
    error.value = String(e)
  } finally {
    busy.value = false
  }
}

// After a conflict or an expired plan: dry-run again against the current state.
async function replan() {
  busy.value = true
  error.value = ''
  try {
    plan.value = await PlanAction(props.action)
  } catch (e) {
    error.value = String(e)
  } finally {
    busy.value = false
  }
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && !busy.value) emit('close')
}
onMounted(() => window.addEventListener('keydown', onKey))
onUnmounted(() => window.removeEventListener('keydown', onKey))

async function copy() {
  await ClipboardSetText(plan.value.kubectl)
  copied.value = true
  setTimeout(() => (copied.value = false), 1200)
}
</script>

<template>
  <div class="overlay" @click.self="emit('close')">
    <div class="dialog" role="dialog" aria-modal="true">
      <header>
        <span class="dry">{{ t('dry-run · nothing changed yet') }}</span>
        <h2>{{ plan.summary }}</h2>
      </header>

      <p>{{ plan.explanation }}</p>

      <div v-for="w in plan.warnings" :key="w" class="warn">{{ w }}</div>

      <h3>{{ t('Same change with kubectl') }}</h3>
      <button class="cmd mono" :title="t('Copy')" @click="copy">{{ copied ? t('Copied ✓') : plan.kubectl }}</button>

      <h3>{{ t('What changes (server-side dry-run)') }}</h3>
      <pre class="diff mono"><div v-for="(l, i) in diffLines" :key="i" :class="l.cls">{{ l.text || ' ' }}</div></pre>
      <details>
        <summary>{{ t('Patch that will be sent') }}</summary>
        <pre class="mono">{{ plan.patch }}</pre>
        <p class="muted small">{{ t('metadata.resourceVersion pins the patch to the version you reviewed: if someone changes the object in the meantime, the API server rejects it.') }}</p>
      </details>

      <div v-if="plan.production" class="prod">
        <label>{{ t('This looks like a production context. To confirm, type:') }} <code>{{ action.name }}</code>
          <input v-model="typed" class="mono" autofocus spellcheck="false" />
        </label>
      </div>

      <p v-if="error" class="error">{{ error }} <button @click="replan">{{ t('Review again') }}</button></p>

      <footer>
        <button @click="emit('close')">{{ t('Cancel') }}</button>
        <button class="apply" :disabled="!canApply" @click="apply">{{ busy ? t('Applying…') : t('Apply change') }}</button>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.overlay { position: fixed; inset: 0; background: var(--overlay); display: grid; place-items: center; z-index: 100; }
.dialog { width: min(760px, 92vw); max-height: 88vh; overflow-y: auto; background: var(--panel); border: 1px solid var(--border); border-radius: 10px; padding: 20px 22px; }
h2 { margin: 4px 0 8px; font-size: 18px; }
h3 { margin: 16px 0 6px; font-size: 12px; text-transform: uppercase; letter-spacing: 0.04em; color: var(--muted); }
p { line-height: 1.5; }
.dry { font-size: 11px; text-transform: uppercase; letter-spacing: 0.05em; color: var(--accent); }
.warn { padding: 8px 10px; border: 1px solid var(--warning); background: var(--warning-bg); border-radius: 6px; margin: 6px 0; }
.cmd { width: 100%; text-align: left; }
.diff { background: var(--code-bg); padding: 8px 0; border-radius: 6px; overflow-x: auto; margin: 0; }
.diff div { padding: 0 10px; white-space: pre; }
.diff .add { background: var(--ok-tint); color: var(--ok); }
.diff .del { background: var(--error-tint); color: var(--error); }
.diff .hunk { color: var(--accent); }
.diff .file { color: var(--muted); }
details { margin-top: 10px; }
summary { cursor: pointer; color: var(--muted); }
details pre { background: var(--code-bg); padding: 8px 10px; border-radius: 6px; white-space: pre-wrap; word-break: break-all; }
.small { font-size: 12px; }
.muted { color: var(--muted); }
.prod { margin-top: 14px; padding: 10px; border: 1px solid var(--error); border-radius: 6px; background: var(--error-bg); }
.prod input { display: block; margin-top: 6px; width: 100%; font: inherit; color: var(--text); background: var(--panel-2); border: 1px solid var(--border); border-radius: 6px; padding: 6px 8px; }
.error { color: var(--error); }
footer { display: flex; justify-content: flex-end; gap: 8px; margin-top: 16px; }
.apply { background: var(--accent); color: var(--on-accent); border-color: var(--accent); font-weight: 600; }
.apply:disabled { opacity: 0.4; cursor: not-allowed; }
</style>
