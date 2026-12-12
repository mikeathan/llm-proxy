import type { AutomationDraftResponse, DraftReadyPayload } from '../../types/setup'

// "Every morning" chats start at 07:00; the owner confirms it in the form (the plan's step 4, automation-authoring-ux).
export const DAILY_MORNING_CRON = '0 7 * * *'

/** The chat's draft in the shape the new-automation form already takes from a draft card ("Change it"). */
export function chatDraftToPayload(draft: AutomationDraftResponse, workspaceId: string): DraftReadyPayload {
  return {
    name: draft.name,
    task: draft.task_content,
    trigger: draft.suggested_trigger === 'daily' ? { type: 'cron', value: DAILY_MORNING_CRON } : { type: 'manual', value: '' },
    tools: [...draft.allowed_tools],
    ...(draft.warnings.length ? { notes: [...draft.warnings] } : {}),
    network_grant: draft.network_grant,
    workspace_id: workspaceId,
  }
}
