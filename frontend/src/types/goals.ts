// Standing goals as GET /admin/api/goals reports them (backend goalView): an outcome the owner states once and the assistant works at over days.
export type GoalStatus = 'proposed' | 'active' | 'running' | 'paused' | 'waiting_for_you' | 'blocked' | 'achieved' | 'abandoned' | 'dismissed'

export type GoalProgress = 'none' | 'some' | 'done_candidate'

/** Something the owner does to a goal; the name is the last part of the route. */
export type GoalAction = 'pause' | 'resume' | 'abandon' | 'confirm' | 'reopen' | 'approve' | 'dismiss'

export type GoalEntryKind = 'tick' | 'steer' | 'state'

export interface GoalEntry {
  at: string
  kind: GoalEntryKind
  progress?: GoalProgress
  summary: string
  findings?: string[]
}

export interface GoalLast {
  at: string
  progress?: GoalProgress
  summary: string
}

export interface GoalItem {
  id: string
  workspace: string
  title: string
  outcome: string
  success_check?: string
  constraints?: string
  status: GoalStatus
  every_minutes: number
  /** RFC 3339, UTC. */
  deadline: string
  created_at: string
  next_tick_at?: string
  /** What the assistant waits on the owner for. */
  question?: string
  /** Why a goal is paused or blocked. */
  note?: string
  last?: GoalLast
  /** Sent with a single goal only. */
  journal?: GoalEntry[]
}

/** The list; `available` is false while the goals service is off (the Reminders stack is not running), and the section is then left out. */
export interface GoalList {
  items: GoalItem[]
  available: boolean
}

/** What the new-goal form sends: the owner's own words and two limits. */
export interface GoalDraft {
  workspace: string
  title: string
  outcome: string
  success_check: string
  constraints: string
  check_every_hours: number
  days: number
}

/** What a chat hands the new-goal form ("make this a goal"): the owner's first words and the chat's workspace. */
export interface GoalSeed {
  workspace: string
  outcome: string
}
