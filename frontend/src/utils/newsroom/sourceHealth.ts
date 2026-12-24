import { formatRelativeTime } from '../format/time'
import { HEALTH_WORDS } from '../../constants/newsroom'
import type { BriefSourceHealth, SourceHealthLine, SourceHealthSummary } from '../../types/newsroom'

/** A source whose newest story is older than this has gone quiet: it answers, and brings nothing. */
const QUIET_MS = 7 * 24 * 3_600_000

function line(h: BriefSourceHealth, now: number): SourceHealthLine {
  if (h.problem) return { name: h.name, state: 'failing', words: h.failing_since ? HEALTH_WORDS.failing(h.problem, formatRelativeTime(h.failing_since)) : h.problem }
  // An empty answer is no fault: a warnings feed is empty whenever no warning is in force.
  if (!h.newest) return { name: h.name, state: 'ok', words: h.items ? HEALTH_WORDS.undated(h.items) : HEALTH_WORDS.empty }
  const quiet = now - Date.parse(h.newest) > QUIET_MS
  return { name: h.name, state: quiet ? 'quiet' : 'ok', words: HEALTH_WORDS.newest(formatRelativeTime(h.newest)) }
}

/** How a topic's sources answered last time: one line for the card and one per source, those that need a look first. Null when nothing is recorded yet. */
export function healthOf(health: readonly BriefSourceHealth[] | undefined, now = Date.now()): SourceHealthSummary | null {
  if (!health?.length) return null
  const order = { failing: 0, quiet: 1, ok: 2 }
  const lines = health.map((h) => line(h, now)).sort((a, b) => order[a.state] - order[b.state])
  const failing = lines.filter((l) => l.state === 'failing').length
  const quiet = lines.filter((l) => l.state === 'quiet').length
  return { words: HEALTH_WORDS.summary(lines.length, failing, quiet), lines, bad: failing > 0 }
}
