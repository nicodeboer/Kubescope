import { computed, ref, watch } from 'vue'

export type ThemePref = 'system' | 'light' | 'dark'

const KEY = 'kubescope.theme'
const media = window.matchMedia('(prefers-color-scheme: light)')

const stored = localStorage.getItem(KEY)
export const themePref = ref<ThemePref>(stored === 'light' || stored === 'dark' ? stored : 'system')

const systemIsLight = ref(media.matches)
media.addEventListener('change', (e) => (systemIsLight.value = e.matches))

export const resolvedTheme = computed<'light' | 'dark'>(() => {
  if (themePref.value === 'system') return systemIsLight.value ? 'light' : 'dark'
  return themePref.value
})

watch(themePref, (p) => localStorage.setItem(KEY, p))
watch(resolvedTheme, (t) => { document.documentElement.dataset.theme = t }, { immediate: true })
