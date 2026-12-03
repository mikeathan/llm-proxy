/** Where one line of the capability panel stands. */
export type CapabilityStatus = 'ready' | 'needs_you' | 'off'

/** Where the fix for a line is made; the screen turns it into one of its own routes. */
export type CapabilityFixTo = 'workspace_grants' | 'scan_ranges' | 'scan_profiles' | 'guardrails' | 'agent_tools'

/** One thing the assistant can do, in words for a person; `tool` is the id behind it. */
export interface CapabilityItem {
  label: string
  tool?: string
  status: CapabilityStatus
  detail?: string
  fix?: string
  /** A sentence to send as it stands, or to finish when it ends in a space; only a ready line has one. */
  try?: string
  /** Other sentences worth trying on a ready line, worded like `try` (the services area offers them). */
  more?: string[]
  fix_to?: CapabilityFixTo
}

export interface CapabilityArea {
  id: string
  title: string
  summary: string
  items: CapabilityItem[]
}

/** What the assistant can do in one workspace, grouped into areas (GET /admin/api/capabilities). */
export interface CapabilityPanel {
  areas: CapabilityArea[]
  ready: number
  needs_you: number
  off: number
  /** What was asked of the assistant to set up that it could not, most often first (the request log in plain words). */
  asked?: CapabilityAsked[]
}

export interface CapabilityAsked {
  text: string
  count: number
}
