// Settings · Attention: the owner's rules for messages the assistant sends on its own (ADR-0137). Off by default, which means every message is sent at once.

export const ATTENTION_INTRO =
  'Decide when the assistant may message you on its own. When this is on, a message that would reach you during quiet hours, or after the daily limit, waits and arrives in one digest instead.'

export const ATTENTION_COVERS_HINT =
  'Covers what the assistant sends on its own: notifications from automations and follow-ups, the failure notices of your automations and the answers of its follow-ups. A message you ask for in a chat, reminders you set, the reports an automation is told to send and network alerts always arrive on time.'

/** The zone the times are read in: the Reminders timezone, or UTC while none is set (the web UI uses the browser's zone, the server cannot). */
export const attentionTimezoneHint = (zone: string | undefined): string =>
  zone ? `Times are in ${zone}, the timezone set under Reminders.` : 'Times are in UTC, because no timezone is set under Reminders. Set it there if you want your own clock.'

export const ATTENTION_DEFAULTS = { quiet_start: '22:00', quiet_end: '07:30', budget: 6, digest_at: '08:00', urgent_cap: 2 } as const
