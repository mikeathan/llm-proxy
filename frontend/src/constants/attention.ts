// Settings · Attention: the owner's rules for messages the assistant sends on its own (ADR-0137). Off by default, which means every message is sent at once.

export const ATTENTION_INTRO =
  'Decide when the assistant may message you on its own. When this is on, a message that would reach you during quiet hours, or after the daily limit, waits and arrives in one digest instead.'

export const ATTENTION_COVERS_HINT =
  'Covers what the assistant sends on its own: notifications from automations and follow-ups, the failure notices of your automations and the answers of its follow-ups. A message you ask for in a chat, reminders you set, the reports an automation is told to send and network alerts always arrive on time.'

/** The zone the times are read in: the Reminders timezone, or UTC while none is set (the web UI uses the browser's zone, the server cannot). */
export const attentionTimezoneHint = (zone: string | undefined): string =>
  zone ? `Times are in ${zone}, the timezone set under Reminders.` : 'Times are in UTC, because no timezone is set under Reminders. Set it there if you want your own clock.'

export const ATTENTION_DEFAULTS = { quiet_start: '22:00', quiet_end: '07:30', budget: 6, digest_at: '08:00', urgent_cap: 2 } as const

// The held list under the rules: shown only while the policy is on and something waits, as plain words.
export const ATTENTION_HELD_TITLE = 'Waiting for the digest'
// While muted the digest waits for the mute to end, so a clock time would be wrong in one of the two orderings (the mute ends before or after the digest time).
export const ATTENTION_MUTED_DIGEST_NOTE = 'They arrive with the next digest, which waits for the mute to end.'
export const attentionHeldLead = (count: number, digestAt: string, muted = false): string =>
  `${count} ${count === 1 ? 'message' : 'messages'} waiting. ${muted ? ATTENTION_MUTED_DIGEST_NOTE : `They arrive together at ${digestAt}.`}`
export const ATTENTION_HELD_NONE = 'Nothing is waiting.'
export const attentionMutedLine = (until: string): string => `Muted until ${until}. Ordinary messages wait for the digest; urgent ones still arrive. Send /unmute in the chat to end it.`
export const attentionHeldCount = (n: number): string => (n > 1 ? `${n} like this` : '')

// The one-line glance on the Reminders page: shown only while a mute runs or something is held, as plain words, with a way to the rules.
export const ATTENTION_GLANCE_LINK = 'Attention settings'
export const attentionGlanceText = (mutedUntil: string | undefined, held: number, quietUntil?: string): string =>
  [quietUntil ? `Quiet hours until ${quietUntil}` : '', mutedUntil ? `Muted until ${mutedUntil}` : '', held ? `${held} held for the next digest` : ''].filter(Boolean).join(' · ')
