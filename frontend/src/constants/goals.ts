import type { GoalAction, GoalEntryKind, GoalProgress, GoalStatus } from '../types/goals'
import type { ChoiceOption, StatusState } from '../types/ui'

export const GOALS_TITLE = 'Goals'
export const GOALS_HINT = 'Tell the assistant an outcome once. It works at it by itself over days, with no more access than the workspace gives an unattended run, and tells you only when it finds something, needs you, or thinks it is done.'
export const GOALS_EMPTY = 'No goals yet. Try “find me a flat under €1,200 in district X”, or “watch this bug until it is fixed upstream”.'
export const GOAL_NEW = 'New goal'
export const GOAL_NEW_TITLE = 'New goal'
export const GOAL_FINISHED_TITLE = 'Finished'
export const GOAL_DETAILS = 'Details'
export const GOAL_HIDE_DETAILS = 'Hide details'
export const GOAL_LOAD_FAILED = 'The goal could not be read.'
export const GOAL_ACTION_FAILED = 'The change could not be made.'
export const GOAL_JOURNAL_EMPTY = 'Nothing yet: the first check has not run.'
export const GOAL_STEER_LABEL = 'Tell it something'
export const GOAL_STEER_HINT = 'Your words go in its notes and it reads them at the next check. They do not change the outcome above.'
export const GOAL_STEER_SEND = 'Send'
export const GOAL_ANSWER_LABEL = 'Your answer'
export const GOAL_STEER_MAX = 500
export const GOAL_FIELD_MAX = 1000
export const GOAL_TITLE_MAX = 120

export const GOAL_STATUS_TAG: Record<GoalStatus, { state: StatusState; label: string }> = {
  proposed: { state: 'info', label: 'Suggested' },
  active: { state: 'queued', label: 'Working' },
  running: { state: 'running', label: 'Checking' },
  paused: { state: 'neutral', label: 'Paused' },
  waiting_for_you: { state: 'warning', label: 'Needs you' },
  blocked: { state: 'error', label: 'Stuck' },
  achieved: { state: 'success', label: 'Done' },
  abandoned: { state: 'neutral', label: 'Given up' },
  dismissed: { state: 'neutral', label: 'Declined' },
}

/** A goal that is still in progress: anything not finished. */
export const GOAL_FINISHED_STATUSES: readonly GoalStatus[] = ['achieved', 'abandoned', 'dismissed']

export const GOAL_ACTION_LABEL: Record<GoalAction, string> = {
  pause: 'Pause',
  resume: 'Start again',
  abandon: 'Give up',
  confirm: 'It is done',
  reopen: 'Not yet',
  approve: 'Start it',
  dismiss: 'Not now',
}

/** The buttons a status shows: `main` beside the goal, `more` inside its details. The server refuses any other move. */
export const GOAL_ACTIONS: Record<GoalStatus, { main: readonly GoalAction[]; more: readonly GoalAction[] }> = {
  proposed: { main: ['approve', 'dismiss'], more: [] },
  active: { main: ['pause'], more: ['abandon'] },
  running: { main: ['pause'], more: ['abandon'] },
  paused: { main: ['resume'], more: ['abandon'] },
  waiting_for_you: { main: ['confirm', 'reopen'], more: ['abandon'] },
  blocked: { main: ['resume'], more: ['abandon'] },
  achieved: { main: [], more: [] },
  abandoned: { main: [], more: [] },
  dismissed: { main: [], more: [] },
}

/** Which status accepts steering words (the server's own list). */
export const GOAL_STEERABLE: readonly GoalStatus[] = ['active', 'running', 'paused', 'waiting_for_you', 'blocked']

export const GOAL_ABANDON_CONFIRM = { title: 'Give up this goal', confirmText: 'Give up' }

export const GOAL_PROGRESS_LABEL: Record<GoalProgress, string> = { none: 'Nothing new', some: 'Progress', done_candidate: 'Looks done' }
export const GOAL_ENTRY_LABEL: Record<GoalEntryKind, string> = { tick: 'Check', steer: 'You', state: 'Note' }

const HOUR_MINUTES = 60
export const GOAL_EVERY_CHOICES: ChoiceOption[] = [
  { value: '1', label: 'Every hour' },
  { value: '6', label: 'Every 6 hours' },
  { value: '24', label: 'Every day' },
  { value: '72', label: 'Every 3 days' },
  { value: '168', label: 'Every week' },
]
export const GOAL_EVERY_DEFAULT = '24'
export const GOAL_DAYS_CHOICES: ChoiceOption[] = [
  { value: '7', label: 'After 1 week' },
  { value: '14', label: 'After 2 weeks' },
  { value: '30', label: 'After 30 days' },
  { value: '90', label: 'After 90 days' },
]
export const GOAL_DAYS_DEFAULT = '30'

/** The interval in words ("every 6 hours"), for the details. */
export function goalEveryWords(minutes: number): string {
  const hours = Math.round(minutes / HOUR_MINUTES)
  if (hours <= 1) return 'every hour'
  if (hours % 24 === 0) return hours === 24 ? 'every day' : `every ${hours / 24} days`
  return `every ${hours} hours`
}
