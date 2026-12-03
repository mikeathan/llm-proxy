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
}
export const CAPABILITY_AREA_ICON_FALLBACK = 'tool'

export const CAPABILITY_TITLE = 'What I can do here'
export const CAPABILITY_ASKED_TITLE = 'Asked for, not set up'
export const CAPABILITY_ASKED_HINT = 'What you asked the assistant to set up that it could not. It is kept as counts, never your words.'
export const CAPABILITY_NOTE = 'Only you widen access. I can narrow things, never widen them.'
