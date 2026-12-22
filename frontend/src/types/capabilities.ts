/** Where one line of the capability panel stands. */
export type CapabilityStatus = 'ready' | 'needs_you' | 'off'

/** Where the fix for a line is made; the screen turns it into one of its own routes. */
export type CapabilityFixTo = 'workspace_grants' | 'scan_ranges' | 'scan_profiles' | 'guardrails' | 'workspace_guardrails' | 'search' | 'security' | 'agent_tools'

/** One thing the assistant can do, in words for a person; `tool` is the id behind it. */
export interface CapabilityItem {
  label: string
  tool?: string
  status: CapabilityStatus
  detail?: string
  fix?: string
  /** A sentence to send as it stands, or to finish when it ends in a space; only a ready line has one. */
  try?: string
  /** Other sentences worth trying on a ready line: fixed ones, a service's, and ones built from the owner's own data (ADR-0101). */
  more?: CapabilityHint[]
  /** The sources the line works on (the script line), each with its kind and a sentence to finish about it. */
  sources?: CapabilitySource[]
  /** One fixed line under the ideas, outside their fold (what the line cannot do). */
  note?: string
  /** A short sentence on a ready line about something still to set up; `fix_to` then says where. */
  notice?: string
  fix_to?: CapabilityFixTo
}

/** One source named on a line: an HTTP source or an MCP server, and the sentence its chip puts in the message box. */
export interface CapabilitySource {
  name: string
  kind: 'http' | 'mcp'
  say: string
}

/** One more sentence for a line: `say` goes in the message box, `note` (a device's name, when) is shown beside it and never sent. */
export interface CapabilityHint {
  say: string
  note?: string
}

/** Where a "worth a look" item opens, when it is a screen rather than a sentence. */
export type CapabilityLookTo = 'automations' | 'reminders'

/** One thing worth a look now, from the owner's own data: a sentence to send, or a screen to open. */
export interface CapabilityLookItem {
  text: string
  say?: string
  to?: CapabilityLookTo
  note?: string
}

export interface CapabilityArea {
  id: string
  title: string
  summary: string
  items: CapabilityItem[]
}

/** One example to start from: a short title on a sentence a ready line offers, and the draft tool behind that line. */
export interface CapabilityIdea {
  title: string
  say: string
  tool?: string
}

/** The examples for one purpose; the first one is what a new chat shows. */
export interface CapabilityIdeaGroup {
  id: string
  title: string
  ideas: CapabilityIdea[]
}

/** What the assistant can do in one workspace, grouped into areas (GET /admin/api/capabilities). */
export interface CapabilityPanel {
  areas: CapabilityArea[]
  ready: number
  needs_you: number
  off: number
  /** What is worth a look now: a failed run, new findings, new devices (ADR-0101). */
  look?: CapabilityLookItem[]
  /** Examples to start from, by what they are for. */
  ideas?: CapabilityIdeaGroup[]
  /** What was asked of the assistant to set up that it could not, most often first (the request log in plain words). */
  asked?: CapabilityAsked[]
}

export interface CapabilityAsked {
  text: string
  count: number
  /** Where the refused tool is turned on, when there is a screen for it. */
  fix_to?: CapabilityFixTo
}
