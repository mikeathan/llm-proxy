import type { ModuleHealth, ModuleTraffic } from '../types/stacks'

// The words of the stacks screens. Layer and module titles come from the server; these are the fixed phrases around them.

export const STACK_LOAD_FAILED = 'The modules could not be read. Check that the server is running, then try again.'
export const STACK_SWITCH_FAILED = 'The switch could not be changed. Try again.'

export const STACKS_GROUP_LABEL = 'Stacks'
export const STACKS_INFO = 'Every stack and whether anything of it is on. A stack with nothing on has no menu entry and no board on the dashboard; open its modules to switch one on.'
export const STACKS_MODULES_LINK = 'Open its modules'
export const stackStateLine = (on: number, total: number): string => (on === 0 ? `Off: none of its ${total} modules is on` : `On: ${on} of ${total} modules`)

export const STACK_MODULES_INTRO = 'Every module of this stack, in layers. A module builds on the ones below it. Switch them here; details stay on each module’s own page.'

/** What a module sends, in the status line. */
export const TRAFFIC_WORDS: Record<ModuleTraffic, string> = {
  nothing: 'sends nothing',
  lan: 'LAN',
  internet: 'internet',
  message: 'sends a message',
  listens: 'listens',
}

export const HEALTH_WORDS: Record<ModuleHealth, string> = {
  working: 'Working',
  stopped: 'Stopped',
}

export const MODULE_OFF_WORD = 'Off'
export const MODULE_LAST_RAN_PREFIX = 'last ran'
/** The id a module tile carries, so a pointer to it can scroll there. */
export const moduleElementId = (id: string): string => `module-${id}`
export const goToModuleLabel = (title: string): string => `Go to ${title}`
export const MODULE_BLOCKED_WORD = 'Blocked'

export const stackSummaryLine = (on: number, total: number): string => `${on} of ${total} on`

export const STACK_ALL_FAILED = 'The stack could not be switched as a whole. Some of its modules may have changed and some not; check below, then try again.'
export const STACK_ALL_ON_LABEL = 'Switch stack on'
export const STACK_ALL_OFF_LABEL = 'Switch stack off'
export const STACK_ALL_LABEL = 'Switch this stack on or off, which switches all of its modules'
export const stackOffTitle = (title: string): string => `Switch ${title} off?`
export const STACK_OFF_MESSAGE =
  'Switching the stack off switches off every module of it that is on, so it stops watching and sending. Your settings and what it already found are kept, and its menu entry and dashboard board are hidden until a module is switched on again. To bring the stack back, open Settings → Stacks.'
export const STACK_OFF_CONFIRM = 'Switch off'
export const stackOnTitle = (title: string): string => `Switch every ${title} module on?`
export const STACK_ON_MESSAGE =
  'Switching the stack on switches on every module of it that is off, including the ones that scan, listen or send. Each module says what it does under About, and a module the Guardrails block stays blocked. You can switch any of them off again one by one, or the whole stack off at once.'
export const STACK_ON_CONFIRM = 'Switch stack on'
export const STACK_IS_OFF_LINE = 'Off: no module of this stack is on. Switch one on below to bring the stack back. This page stays reachable from Settings → Stacks.'

export const LEFT_BLOCKED_PREFIX = 'Now waiting for it: '

/** The Agents page. Activity is the page without a tab. */
export const AGENTS_TITLE = 'Agents'
export const AGENTS_SUBTITLE = 'The tools the agents on this computer can use, and what to do if something looks wrong.'
export const AGENTS_LOCKDOWN_LABEL = 'Lock down'
export const AGENTS_TAB_LABELS = { tools: 'Tools', modules: 'Modules' } as const

/** Where a module's switch used to be, on its detail card. */
export const MODULE_SWITCHED_ON_NOTE = 'Switched on.'
export const MODULE_SWITCHED_OFF_NOTE = 'Switched off.'
export const MODULES_LINK_LABEL = 'Switch it on the Modules tab'

// What a module says about itself, and the coverage line on the Network overview.
export const MODULE_ABOUT_TITLE = 'What it does'
export const MODULE_ABOUT_LABELS = { watches: 'Watches', never: 'Never', shows_up: 'Shows up' } as const
export const MODULE_SETTINGS_LINK = 'Settings'
export const FOUND_BY_PREFIX = 'Found by'
export const FOUND_BY_OFF = 'off. Switch it on to keep this check running.'
export const COVERAGE_OPEN_MODULES = 'Open the Modules tab'
export const coverageLine = (on: number, total: number): string => `${on} of ${total} protections are watching`
export const COVERAGE_UNREAD = 'What is watching could not be read, so nothing is said about it here.'
export const COVERAGE_ALL_ON = 'Every protection is on.'
export const COVERAGE_OFF_INTRO = 'Off, and what each would watch:'
export const HELP_MODULES_TITLE = 'What each switch does'

/** The Reminders page. The list of reminders is the page without a tab. */
export const REMINDERS_LIST_LABEL = 'Reminders'
export const REMINDERS_TAB_LABELS = { modules: 'Modules' } as const

/** The Radio page. Sensors is the page without a tab. */
export const RADIO_TITLE = 'Radio'
export const RADIO_SUBTITLE = 'Listen to the radio around this computer, and see what is there.'
export const RADIO_LISTENING_LABEL = 'Listening'
export const RADIO_TAB_LABELS = { modules: 'Modules' } as const
