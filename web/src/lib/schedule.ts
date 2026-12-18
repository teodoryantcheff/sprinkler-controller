import type { StartRule } from './api.svelte'

// The API omits zero-valued numbers. New-program defaults must not change
// the active rule of an existing program on a rename.
export function editStartRule(defaults: StartRule, saved: StartRule): StartRule {
  const rule = { ...defaults, ...saved }
  if (saved.kind === 'repeat') rule.count = saved.count ?? 0
  if (saved.kind === 'solar') rule.offset_min = saved.offset_min ?? 0
  return rule
}

// Build an ISO calendar date independently of the phone's date format.
export function localDateKey(ms: number, timeZone: string): string {
  const parts = new Intl.DateTimeFormat('en', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(ms)
  const part = (name: string) => parts.find((p) => p.type === name)?.value
  return `${part('year')}-${part('month')}-${part('day')}`
}

// Use UTC only for arithmetic on calendar dates, never for valve times.
export function weekDates(first: string): string[] {
  const date = new Date(first)
  return Array.from({ length: 7 }, () => {
    const key = date.toISOString().slice(0, 10)
    date.setUTCDate(date.getUTCDate() + 1)
    return key
  })
}
