import { formatAbsoluteTime, formatRelativeTime } from '../format/time'
import { goalEveryWords } from '../../constants/goals'
import type { GoalItem } from '../../types/goals'

/** The one line that says what a goal is doing, or what it waits for, in plain words. */
export function goalCue(g: GoalItem, nowMs: number = Date.now()): string {
  switch (g.status) {
    case 'proposed':
      return 'The assistant suggested this. Nothing has started.'
    case 'active':
      return g.next_tick_at ? `Looks again ${formatRelativeTime(g.next_tick_at, nowMs)}` : 'Waiting for its next check'
    case 'running':
      return 'Checking now'
    case 'paused':
      return g.note ? `Paused. ${g.note}` : 'Paused'
    case 'waiting_for_you':
      return g.question ? 'Waiting for your answer' : 'It looks done. Confirm, or say what is left.'
    case 'blocked':
      return `${g.note ?? 'No progress.'} Tell it what to change, or start it again.`.trim()
    case 'achieved':
      return 'Done'
    case 'abandoned':
      return 'Given up'
    case 'dismissed':
      return 'Declined'
  }
}

/** The facts under a goal's details: how often and until when. */
export function goalLimits(g: GoalItem): string {
  return `Checks ${goalEveryWords(g.every_minutes)} · stops ${formatAbsoluteTime(g.deadline)}`
}
