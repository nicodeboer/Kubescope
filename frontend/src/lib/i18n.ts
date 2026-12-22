// English is the base language and is written in the components; a
// translation is looked up by that English text, so a missing one simply
// stays English. The backend does the same (internal/i18n).
import { ref, watch } from 'vue'
import { nl } from './nl'

export const languages = { en: 'English', nl: 'Nederlands' } as const
export type Language = keyof typeof languages

const dictionaries: Partial<Record<Language, Record<string, string>>> = { nl }
const KEY = 'kubescope.language'

const stored = typeof localStorage === 'undefined' ? null : localStorage.getItem(KEY)
export const language = ref<Language>(stored === 'nl' ? stored : 'en')

watch(language, (l) => localStorage.setItem(KEY, l))
watch(language, (l) => { if (typeof document !== 'undefined') document.documentElement.lang = l }, { immediate: true })

/** Translates a text; {name} placeholders are filled from params. */
export function t(english: string, params: Record<string, string | number> = {}): string {
  const text = dictionaries[language.value]?.[english] ?? english
  return text.replace(/\{(\w+)\}/g, (match, name) => (name in params ? String(params[name]) : match))
}
