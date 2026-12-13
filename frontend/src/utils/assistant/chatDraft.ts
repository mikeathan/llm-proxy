import type { AutomationDraftResponse, DraftReadyPayload } from '../../types/setup'
import type { Schedule, TimeOfDay, TriggerValue } from '../../types/schedule'
import { toTrigger } from '../automation/schedule'

// "Every morning" chats start at 07:00; the owner confirms it in the form.
export const DAILY_MORNING: TimeOfDay = '07:00'

/** The schedule a draft suggests; the trigger is written by toTrigger, never by hand. */
export function suggestedSchedule(draft: Pick<AutomationDraftResponse, 'suggested_trigger' | 'suggested_value'>): Schedule {
  if (draft.suggested_trigger === 'daily') return { kind: 'daily', time: DAILY_MORNING }
  if (draft.suggested_trigger === 'file' && draft.suggested_value) return { kind: 'file', glob: draft.suggested_value }
  return { kind: 'manual' }
}

/** The chat's draft in the shape the new-automation form already takes from a draft card ("Change it"). */
export function chatDraftToPayload(draft: AutomationDraftResponse, workspaceId: string): DraftReadyPayload {
  const trigger: TriggerValue = toTrigger(suggestedSchedule(draft))
  return {
    name: draft.name,
    task: draft.task_content,
    trigger: { type: trigger.type as DraftReadyPayload['trigger']['type'], value: trigger.value },
    tools: [...draft.allowed_tools],
    ...(draft.warnings.length ? { notes: [...draft.warnings] } : {}),
    network_grant: draft.network_grant,
    workspace_id: workspaceId,
  }
}
