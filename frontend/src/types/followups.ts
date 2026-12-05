// Follow-ups as GET /admin/api/followups reports them (backend followUpView): notes the assistant left for itself to act on later (ADR-0117).
export type FollowUpStatus = 'open' | 'running' | 'done' | 'failed' | 'missed' | 'cancelled'

export interface FollowUpItem {
  id: string
  workspace: string
  // The assistant's own note, shown to its owner.
  task: string
  // RFC 3339, UTC.
  due_at: string
  status: FollowUpStatus
  // The answer of a finished run.
  result?: string
  // Why a follow-up failed or was missed.
  note?: string
  finished_at?: string
}

export interface FollowUpList {
  items: FollowUpItem[]
}
