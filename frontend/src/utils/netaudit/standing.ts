import type { NetworkStanding } from '../../types/netaudit'

const days = (n: number): string => `${n} ${n === 1 ? 'day' : 'days'}`

/** How long the open problems have lasted; empty when none has a history. */
export function ageSentence(s: NetworkStanding): string {
  if (!s.tracked) return ''
  if (s.tracked === 1) return `Open for ${days(s.oldest_days)}.`
  return `Half have been open ${days(s.median_days)} or more, the oldest ${s.oldest_days}.`
}

/** What the last week brought; empty while there is no history. */
export const weekSentence = (s: NetworkStanding): string => (s.history_since ? `Last 7 days: ${s.week.opened} new, ${s.week.resolved} gone.` : '')
