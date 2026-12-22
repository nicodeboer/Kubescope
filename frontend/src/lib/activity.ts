import type { kube } from '../../wailsjs/go/models'

/** One activity entry as a line of text, for the clipboard. */
export function activityLine(e: kube.ActivityEntry, time: string): string {
  const count = e.count > 1 ? ` ×${e.count}` : ''
  return `${time} ${e.ok ? 'ok' : 'error'} ${e.command} | ${e.summary}${count} (${e.durationMs} ms)`
}
