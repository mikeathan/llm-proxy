// Words of Agents · Tools · Scripts.
import type { ScriptsFilter, ScriptStanding } from '../types/agentHousekeeping'

export const SCRIPTS_KEPT = 'A script you add stays here until you remove it, also when no panel shows it.'
export const SCRIPTS_EMPTY = 'No scripts yet'
export const SCRIPTS_EMPTY_HINT = 'Ask the assistant to compute something from a source or an MCP server, such as a total or a ranking. What it builds is kept here once you add it.'
export const SCRIPTS_BUILD = 'Build a script'
/** The start of the sentence Build a script puts in the assistant's box; the owner finishes it. */
export const SCRIPTS_BUILD_PROMPT = 'Build a script that '
export const SCRIPTS_SELECT = 'Select'
export const SCRIPTS_SELECT_DONE = 'Done'
export const SCRIPTS_SELECT_ALL = 'Select all'
/** A script saved before the service kept dates. */
export const SCRIPTS_NO_DATE = 'Built earlier'
export const SCRIPTS_SEARCH = 'Find a script'
export const SCRIPTS_FILTER = 'Show the scripts that are'
export const SCRIPTS_FILTERS = [
  { value: 'all', label: 'All' },
  { value: 'look', label: 'Needs a look' },
  { value: 'unused', label: 'On no panel' },
  { value: 'off', label: 'Switched off' },
] as const satisfies readonly { value: ScriptsFilter; label: string }[]
export const SCRIPTS_NONE_MATCH = 'No script matches. Pick All or clear the search.'
export const scriptsSelected = (n: number) => `${n} selected`
export const scriptsRemoveSelected = (n: number) => `Remove ${n}`

export const SCRIPT_STANDING_WORDS: Record<ScriptStanding, string> = {
  ok: 'last run worked', idle: 'not run yet', off: 'switched off', failing: 'last run failed', gone: 'nothing to read',
}
export const SCRIPT_CHANGE = 'Change'
export const SCRIPT_CHANGE_LABEL = 'What should change?'
export const SCRIPT_CHANGE_HINT = 'The model rewrites this script and tries it on your data now, which takes a few minutes. This one stays as it is until you replace it.'
export const SCRIPT_CHANGE_BUILD = 'Build the change'
export const SCRIPT_CHANGE_FAILED = 'The change was not started.'
/** As much as the server takes: what the script was first asked is sent with it. */
export const SCRIPT_CHANGE_MAX = 400
export const SCRIPT_SHOW_PANEL = 'Show it in a panel'
export const SCRIPT_ON_NO_PANEL = 'On no panel'
export const scriptShownBy = (panels: readonly string[]) => `Shown by ${panels.join(', ')}`
