import type { CapabilityStatus } from '../types/capabilities'
import type { StatusState } from '../types/ui'

export const CAPABILITY_STATUS_LABEL: Record<CapabilityStatus, string> = {
  ready: 'Ready',
  needs_you: 'Needs you',
  off: 'Not available',
}

export const CAPABILITY_STATUS_STATE: Record<CapabilityStatus, StatusState> = {
  ready: 'success',
  needs_you: 'running',
  off: 'neutral',
}

/** Icon per area id; an area the backend adds later falls back to the tool icon. */
export const CAPABILITY_AREA_ICON: Record<string, string> = {
  files: 'document',
  network: 'globe',
  computer: 'computer',
  reminders: 'bell',
  services: 'tool',
  build: 'lightning',
  memory: 'memory',
  newsroom: 'nav-newsroom',
  web: 'search',
  messages: 'message',
  terminal: 'terminal',
}
export const CAPABILITY_AREA_ICON_FALLBACK = 'tool'
/** Icon per idea group. */
export const CAPABILITY_IDEA_ICON: Record<string, string> = {
  make: 'lightning',
  dashboard: 'nav-overview',
  told: 'bell',
  auto: 'nav-automations',
  check: 'computer',
  find: 'search',
}

// The sheet's sections that are not an area of the panel.
export const CAPABILITY_IDEAS = 'ideas'
export const CAPABILITY_SETUP = 'setup'
export const CAPABILITY_IDEAS_LABEL = 'Ideas'
export const CAPABILITY_SETUP_LABEL = 'To set up'
// A phone's list of the sections, and the way back to it.
export const CAPABILITY_EVERYTHING = 'everything'
export const CAPABILITY_EVERYTHING_LABEL = 'Everything'
export const CAPABILITY_BACK = 'Back to everything'
export const CAPABILITY_NAV_LABEL = 'What to show'
export const CAPABILITY_IDEAS_HINT = 'Pick one: it goes in the message box for you to change or send.'
export const CAPABILITY_IDEAS_NONE = 'No examples yet. See “To set up” for what is missing.'
export const CAPABILITY_SEE_ALL = 'See everything I can do'
/** How many ideas a new chat shows, and how many sentences a line shows before the rest is folded. */
export const CAPABILITY_HOME_IDEAS = 6
export const CAPABILITY_HOME_IDEAS_PHONE = 4
export const CAPABILITY_LINE_SENTENCES = 3

export const CAPABILITY_TITLE = 'What I can do here'
export const CAPABILITY_ASKED_TITLE = 'Asked for, not set up'
export const CAPABILITY_ASKED_HINT = 'What you asked the assistant to set up that it could not. It is kept as counts, never your words.'
export const CAPABILITY_NOTE = 'Only you widen access. I can narrow things, never widen them.'
// The sheet's find box and a line's fold (Feature Builder discoverability plan, D2).
export const CAPABILITY_FIND = 'Search examples and tools'
export const CAPABILITY_FIND_SHORT = 'Search'
export const capabilityFindNone = (q: string) => `Nothing matches “${q}”.`
export const CAPABILITY_DETAILS = 'Details'
export const capabilityMoreLabel = (n: number) => `${n} more`
export const CAPABILITY_LESS = 'Show less'
export const CAPABILITY_SOURCES_LABEL = 'Build over'
export const CAPABILITY_SOURCE_KIND = { http: 'HTTP', mcp: 'MCP' } as const
// The quiet line above the areas, when something is worth a look (ADR-0101), and its toggle.
export const capabilityLookLine = (n: number) => `${n} ${n === 1 ? 'thing' : 'things'} worth a look`
export const CAPABILITY_LOOK_SHOW = 'Show'
export const CAPABILITY_LOOK_HIDE = 'Hide'
// An area's lines that cannot be used here, folded under its last one.
export const capabilityOffLine = (n: number) => `${n} not available here`

// Why "Automate" is off for a chat whose last turn failed.
export const AUTOMATE_FAILED_CHAT = 'The last turn of this chat failed. Run it again first.'
