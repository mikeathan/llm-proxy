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

export const CAPABILITY_TITLE = 'What I can do here'
export const CAPABILITY_ASKED_TITLE = 'Asked for, not set up'
export const CAPABILITY_ASKED_HINT = 'What you asked the assistant to set up that it could not. It is kept as counts, never your words.'
export const CAPABILITY_NOTE = 'Only you widen access. I can narrow things, never widen them.'
// The sheet's find box and a line's fold (Feature Builder discoverability plan, D2).
export const CAPABILITY_FIND = 'Find what I can do'
export const capabilityFindNone = (q: string) => `Nothing matches “${q}”.`
export const CAPABILITY_DETAILS = 'Details'
export const capabilityMoreLabel = (n: number) => `${n} more to try`
// A line with more than CAPABILITY_MORE_FOLD_AT ideas shows the first CAPABILITY_MORE_SHOWN and folds the rest behind a Show more.
export const CAPABILITY_MORE_FOLD_AT = 4
export const CAPABILITY_MORE_SHOWN = 3
export const capabilityShowMore = (n: number) => `Show ${n} more`
export const CAPABILITY_SHOW_FEWER = 'Show fewer'
export const CAPABILITY_SOURCES_LABEL = 'Build over'
export const CAPABILITY_SOURCE_KIND = { http: 'HTTP', mcp: 'MCP' } as const
// The quiet line above the areas, when something is worth a look (ADR-0101), and its toggle.
export const capabilityLookLine = (n: number) => `${n} ${n === 1 ? 'thing' : 'things'} worth a look`
// The quiet line above the areas when something waits on the owner, beside the look line.
export const capabilityNeedsLine = (n: number) => `${n} ${n === 1 ? 'needs' : 'need'} you`
export const CAPABILITY_LOOK_SHOW = 'Show'
export const CAPABILITY_LOOK_HIDE = 'Hide'
// A line's off neighbours, folded into one muted row on the home: "1 more is off · Deep check one device".
export const capabilityOffLine = (labels: string[]) => `${labels.length} more ${labels.length === 1 ? 'is' : 'are'} off · ${labels.join(', ')}`

// Why "Automate" is off for a chat whose last turn failed.
export const AUTOMATE_FAILED_CHAT = 'The last turn of this chat failed. Run it again first.'
