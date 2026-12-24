import type { OpenNow } from '../../types/places'

const DAYS: Readonly<Record<string, string>> = { Mo: 'Mon', Tu: 'Tue', We: 'Wed', Th: 'Thu', Fr: 'Fri', Sa: 'Sat', Su: 'Sun', PH: 'Public holidays', SH: 'School holidays' }

/** Published opening hours, one line for each part, with the days as people write them. */
export function hoursLines(hours: string): string[] {
  if (hours.trim() === '24/7') return ['Always open']
  return hours.split(';').map((part) => part.trim()
    .replace(/\b(Mo|Tu|We|Th|Fr|Sa|Su|PH|SH)\b/g, (d) => DAYS[d]!)
    .replace(/\b(off|closed)\b/g, 'closed')
    .replace(/,(?=\S)/g, ', ')).filter(Boolean)
}

/** "Open until 17:00", "Closed, opens Mon 09:00". */
export function openWords(now: OpenNow): string {
  if (now.open) return now.until ? `Open until ${now.until}` : 'Open'
  return now.until ? `Closed, opens ${now.until}` : 'Closed'
}
