import type { FollowUpStatus } from '../types/followups'
import type { ReminderStatus } from '../types/reminders'
import type { ScheduleKind } from '../types/schedule'
import type { StatusState } from '../types/ui'

export const RECENT_REMINDERS_SHOWN = 5

// Backend reminders.InAppChannel: no connector, shown here only.
export const IN_APP_CHANNEL = 'in-app'

export const RELOAD_HINT = 'Check that the service is running, then reload the page.'

export const REMINDER_EXAMPLE = 'Ask the assistant: "remind me tomorrow morning to call the bank".'

// The outcome of a finished reminder, in plain words.
export const REMINDER_OUTCOME_TAG: Partial<Record<ReminderStatus, { state: StatusState; label: string }>> = {
  done: { state: 'success', label: 'Sent' },
  missed: { state: 'warning', label: 'Missed' },
  failed: { state: 'error', label: 'Failed' },
}

// Where reminders go. The web UI always gets them; a connector that is switched on gets them too until it is
// ticked off, so one switched on later is included without further setup.
export const DELIVER_TO_HINT =
  'Where a reminder goes when you do not name a channel. One asked for in a chat app is answered there; one that names a channel goes only there.'
export const WEB_UI_LABEL = 'Web UI'
export const TIMEZONE_HINT =
  'Used when a reminder comes from a chat app, which does not report your timezone. The web UI always uses your browser timezone.'
export const UNKNOWN_TIMEZONE_ERROR = 'Not a known timezone. Use a name such as Europe/London.'

// Snooze: how far an upcoming reminder can be pushed with one choice (minutes; the server allows 1 to 1440).
export const REMINDER_SNOOZE_CHOICES = [
  { minutes: 10, label: '10 minutes' },
  { minutes: 60, label: '1 hour' },
  { minutes: 180, label: '3 hours' },
  { minutes: 1440, label: 'Tomorrow' },
] as const
export const REMINDER_SNOOZE_PROMPT = 'Snooze…'

// Follow-ups: notes the assistant left for itself (ADR-0117). The section appears only while there is one.
// In a read-only list that mixes both kinds, the cue that a row is the assistant's own note and not a reminder the owner set.
export const FOLLOWUP_KIND_CUE = 'Assistant follow-up'
export const FOLLOWUPS_TITLE = 'Follow-ups'
export const FOLLOWUPS_HINT = 'Things the assistant will look into again by itself. It runs with the access that chat had, never more, and tells you what it finds.'
export const FOLLOWUP_TAG: Record<FollowUpStatus, { state: StatusState; label: string }> = {
  open: { state: 'queued', label: 'Waiting' },
  running: { state: 'running', label: 'Running' },
  done: { state: 'success', label: 'Done' },
  failed: { state: 'error', label: 'Failed' },
  missed: { state: 'warning', label: 'Missed' },
  cancelled: { state: 'neutral', label: 'Cancelled' },
}
export const FOLLOWUP_CANCEL = 'Cancel follow-up'
export const FOLLOWUP_DELETE = 'Delete follow-up'
// A note or an answer longer than this is folded to a few lines, with a control that shows the whole of it.
export const FOLLOWUP_FOLD_CHARS = 180
export const FOLLOWUP_SHOW_MORE = 'Show more'
export const FOLLOWUP_SHOW_LESS = 'Show less'
// The ones that ended are folded under one line; the waiting and running ones are always shown.
export const followUpsFinished = (n: number) => `Finished · ${n}`
export const FOLLOWUPS_CLEAR = 'Clear finished'
export const FOLLOWUPS_CLEAR_CONFIRM = { title: 'Clear finished follow-ups', message: 'Every follow-up that has run, failed, was missed or was cancelled is removed. The waiting ones stay.', confirmText: 'Clear' }
// A note can be 2000 characters of the model's prompt: a dialog quotes its start.
const CONFIRM_QUOTE_CHARS = 120
const quote = (task: string) => (task.length > CONFIRM_QUOTE_CHARS ? `${task.slice(0, CONFIRM_QUOTE_CHARS - 1).trimEnd()}…` : task)
export const followUpCancelConfirm = (task: string) => ({ title: 'Cancel follow-up', message: `The assistant will not come back to "${quote(task)}".`, confirmText: 'Cancel follow-up', cancelText: 'Keep it' })
export const followUpDeleteConfirm = (task: string) => ({ title: 'Delete follow-up', message: `Remove "${quote(task)}" from the list.`, confirmText: 'Delete' })
export const followUpsCleared = (n: number) => (n === 1 ? '1 follow-up cleared' : `${n} follow-ups cleared`)
// The reminders' History can be cleared at once; the upcoming ones stay.
export const REMINDERS_CLEAR_HISTORY = 'Clear history'
export const REMINDERS_CLEAR_HISTORY_CONFIRM = { title: 'Clear reminder history', message: 'Every sent, missed and failed reminder is removed. The upcoming ones stay.', confirmText: 'Clear' }

// A paused repeating reminder, shown beside the upcoming ones.
export const REMINDER_PAUSED_TAG = { state: 'neutral', label: 'Paused' } as const satisfies { state: StatusState; label: string }

// A repeating reminder that is switched on starts as "every day" at the reminder's time.
export const DEFAULT_REPEAT_DAY = '*'

// A reminder repeats at a time of day, never "every few minutes" or "manual only".
export const REMINDER_REPEAT_KINDS = ['daily', 'weekdays', 'weekly', 'monthly', 'custom'] as const satisfies readonly ScheduleKind[]

// A recurring reminder's end date means the end of that day.
export const REMINDER_UNTIL_TIME = '23:59'

// The channel choices that exist whatever is connected.
export const IN_APP_CHANNEL_LABEL = 'Web UI only'
