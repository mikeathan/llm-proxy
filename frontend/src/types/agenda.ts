import type { FollowUpItem } from './followups'
import type { ReminderItem } from './reminders'

// One line of "what is coming up": a reminder the owner set, or a note the assistant left for itself. `at` (RFC 3339) is what the list is ordered by.
export type AgendaEntry =
  | { kind: 'reminder'; key: string; at: string; reminder: ReminderItem }
  | { kind: 'followup'; key: string; at: string; followUp: FollowUpItem }
