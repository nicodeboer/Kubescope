import { describe, expect, it } from 'vitest'
import { nl } from './nl'
import { language, t } from './i18n'
import { edgeStyle, kindStyle } from './kinds'
import { activityLine } from './activity'

const sources = import.meta.glob('../**/*.{vue,ts}', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

describe('i18n', () => {
  it('has a Dutch text for every t() call and kind description', () => {
    const used = Object.entries(sources)
      .filter(([path]) => !path.endsWith('.test.ts'))
      .flatMap(([, code]) => [...code.matchAll(/\bt\('((?:[^'\\]|\\.)*)'/g)].map((m) => m[1].replace(/\\(.)/g, '$1')))
    const data = [
      ...Object.values(kindStyle).map((k) => k.description),
      ...Object.values(edgeStyle).flatMap((e) => [e.label, e.description]),
    ]
    expect(used.length).toBeGreaterThan(50)
    expect([...used, ...data].filter((s) => !(s in nl))).toEqual([])
  })

  it('keeps the placeholders', () => {
    const names = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort()
    for (const [en, dutch] of Object.entries(nl)) expect(names(dutch)).toEqual(names(en))
  })

  it('defaults to English and fills in placeholders', () => {
    expect(language.value).toBe('en')
    expect(t('{n} problems', { n: 3 })).toBe('3 problems')
  })

  it('formats an activity entry as one line', () => {
    const e = { command: 'kubectl get pods', ok: false, summary: 'boom', count: 2, durationMs: 5 }
    expect(activityLine(e as never, '10:00:00')).toBe('10:00:00 error kubectl get pods | boom ×2 (5 ms)')
  })
})
