import type { AgendaEntry } from '../../types/agenda'
import type { FollowUpItem } from '../../types/followups'
import type { ReminderItem } from '../../types/reminders'

// What is coming up, soonest first: the reminders still to fire (a paused one has no next time that matters, but is kept so it stays visible
// where it was) and the follow-ups still waiting or running. One place, so the dashboard card and any later view order them the same way.

const UPCOMING_FOLLOWUP: ReadonlySet<FollowUpItem['status']> = new Set(['open', 'running'])
const time = (iso: string): number => Date.parse(iso)

export function upcomingAgenda(open: readonly ReminderItem[], followUps: readonly FollowUpItem[]): AgendaEntry[] {
  const entries: AgendaEntry[] = [
    ...open.map((reminder): AgendaEntry => ({ kind: 'reminder', key: `reminder-${reminder.id}`, at: reminder.fire_at, reminder })),
    ...followUps.filter((f) => UPCOMING_FOLLOWUP.has(f.status)).map((followUp): AgendaEntry => ({ kind: 'followup', key: `followup-${followUp.id}`, at: followUp.due_at, followUp })),
  ]
  // A time that cannot be read sorts last rather than breaking the order (NaN compares false both ways).
  return entries.sort((a, b) => (Number.isNaN(time(a.at)) ? Infinity : time(a.at)) - (Number.isNaN(time(b.at)) ? Infinity : time(b.at)))
}
