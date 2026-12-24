import type { RouteLocationNamedRaw, RouteLocationNormalizedLoaded } from 'vue-router'
import type { SettingsTab } from './admin'

// Route names (plan D18). Navigation goes through the typed builders in
// router/routes.ts; components never concatenate paths or spell a name.
export const ROUTE_NAMES = {
  dashboard: 'dashboard',
  workspaces: 'workspaces',
  workspace: 'workspace',
  workspaceFiles: 'workspace-files',
  workspaceAssistant: 'workspace-assistant',
  workspaceSection: 'workspace-section',
  automations: 'automations',
  automationNew: 'automation-new',
  automationRecordings: 'automation-recordings',
  automation: 'automation',
  automationEdit: 'automation-edit',
  network: 'network',
  agents: 'agents',
  radio: 'radio',
  radioDevice: 'radio-device',
  reminders: 'reminders',
  newsroom: 'newsroom',
  places: 'places',
  models: 'models',
  activity: 'activity',
  settings: 'settings',
  design: 'design',
  login: 'login',
  setup: 'setup',
  notFound: 'not-found',
} as const

export type RouteName = (typeof ROUTE_NAMES)[keyof typeof ROUTE_NAMES]

// The top-level destinations shown in the sidebar (plan D9).
export type Destination = 'dashboard' | 'workspaces' | 'automations' | 'network' | 'agents' | 'radio' | 'reminders' | 'newsroom' | 'places' | 'models' | 'activity' | 'settings'

// The entries of the shell navigation (sidebar and phone tab bar). Assistant and
// Workspace both live under the `workspaces` route destination; the entry that is
// current is told apart by route name (utils/navigation.ts).
export type NavId = 'dashboard' | 'assistant' | 'workspace' | 'automations' | 'network' | 'agents' | 'radio' | 'reminders' | 'newsroom' | 'places' | 'models' | 'activity' | 'settings'

// A named set of destinations the shell folds under one heading: a sidebar group, a heading in
// the phone's More sheet. Stacks is the umbrella for the platform's top-level areas (ADR-0028); Network and
// Agents are its children, and each holds its own modules.
export type NavGroupId = 'stacks'

export interface NavItem {
  id: NavId
  label: string
  icon: string
  to: RouteLocationNamedRaw
  current: boolean
  /** Unread run notifications for this entry. */
  badge: number
  /** A plain dot with no count, for news that is not a run notification (a brief waiting unread): the words a screen reader gets, or '' for no dot. */
  dot: string
  /** Shown in the phone tab bar (the rest sit under More). */
  tab: boolean
  /** The group this destination is listed under; absent for a top-level entry. */
  group?: NavGroupId
}

export interface NavGroup {
  id: NavGroupId
  label: string
  icon: string
  items: NavItem[]
  /** True while one of its destinations is open. */
  current: boolean
  /** Unread run notifications across its destinations. */
  badge: number
  /** The first destination's dot words, so a folded group still shows that something inside waits. */
  dot: string
}

/** One row of the shell navigation: a destination or a group of them, in display order. */
export type NavEntry = { kind: 'item'; item: NavItem } | { kind: 'group'; group: NavGroup }

// The tabs of the Network page, addressable at /network/:tab. Overview is the page without a tab.
export const NETWORK_TABS = ['modules', 'settings'] as const
export type NetworkTab = (typeof NETWORK_TABS)[number]

// The groups of the Network page's Settings tab, kept in the address as `?group=`. The first is the one a link without a group opens.
export const NETWORK_SETTINGS_GROUPS = ['scanning', 'devices', 'router', 'outside', 'data', 'helper'] as const
export type NetworkSettingsGroup = (typeof NETWORK_SETTINGS_GROUPS)[number]

// The tabs of the Models page, addressable at /models/:tab. The models and their providers are the page without a tab; a provider is at
// /models/providers/:provider (ADR-0091). Everything about models is set up here (Constitution III.8 as amended 2026-11-26); what is read
// about them (the running model, calls, speed) is on the dashboard.
export const MODELS_TABS = ['find', 'engine', 'routing'] as const
export type ModelsTab = (typeof MODELS_TABS)[number]
/** The address segment of the provider list and, after it, one provider; it is part of the Models tab, not a tab of its own. */
export const MODELS_PROVIDERS_SEGMENT = 'providers'

// The tabs of the Agents page, addressable at /agents/:tab. Activity is the page without a tab.
export const AGENTS_TABS = ['tools', 'modules'] as const
export type AgentsTab = (typeof AGENTS_TABS)[number]

/** The parts of Agents · Tools, one at a time: the MCP servers, the HTTP sources, the scripts that compute over both, and the dashboard panels. */
export const AGENTS_TOOLS_SECTIONS = ['servers', 'sources', 'scripts', 'panels'] as const
export type AgentsToolsSection = (typeof AGENTS_TOOLS_SECTIONS)[number]

// The tabs of the Radio page, addressable at /radio/:tab. Listening is the page without a tab.
export const RADIO_TABS = ['modules'] as const
export type RadioTab = (typeof RADIO_TABS)[number]

// The tabs of the Reminders page, addressable at /reminders/:tab. The list of reminders is the page without a tab.
export const REMINDERS_TABS = ['modules'] as const
export type RemindersTab = (typeof REMINDERS_TABS)[number]

// The tabs of the Newsroom page, addressable at /newsroom/:tab. Following is the page without a tab; the brief and the feed are read on the dashboard (ADR-0089).
export const NEWSROOM_TABS = ['following', 'settings'] as const
export type NewsroomTab = (typeof NEWSROOM_TABS)[number]

// The tabs of the Places page, addressable at /places/:tab. Setup is the page without a tab; the map is on the dashboard (ADR-0089).
export const PLACES_TABS = ['modules'] as const
export type PlacesTab = (typeof PLACES_TABS)[number]

// Workspace sections addressable at /workspaces/:ws/:section. Files and the
// assistant have their own routes; `settings` is the workspace guardrail layer.
export const WORKSPACE_SECTIONS = ['memory', 'playbooks', 'heartbeat', 'settings'] as const
export type WorkspaceSection = (typeof WORKSPACE_SECTIONS)[number]

// What a Workspaces route addresses (parsed by router/routes.ts →
// workspaceLocation): the workspace, an open file, a section or the assistant.
export interface WorkspaceLocation {
  ws: string | null
  /** Workspace-relative file path; '' when no file is addressed. */
  filePath: string
  section: WorkspaceSection | null
  assistant: boolean
  conversationId: string | null
}

// The parts of a route a view reads, captured as a plain value.
export type RouteSnapshot = Pick<RouteLocationNormalizedLoaded, 'name' | 'params' | 'query' | 'fullPath'>

// Global Settings sections at /settings/:section.
export type SettingsSection = SettingsTab

// The sections a workspace page links to (WorkspaceHeader).
export type WorkspaceNavSection = 'files' | 'assistant' | WorkspaceSection

// Run outcomes the Activity status filter offers (the run ledger records
// finished automation runs only, so "running" is not a ledger state).
export const RUN_STATUS_FILTERS = ['completed', 'warning', 'failed'] as const
export type RunStatusFilter = (typeof RUN_STATUS_FILTERS)[number]

// Activity filters live in the route query so a filtered view is linkable.
export interface ActivityFilters {
  kind?: string
  status?: string
  workspace?: string
  q?: string
  from?: string
  to?: string
  /** The run whose details are open — a link target, not a filter. */
  run?: string
}

declare module 'vue-router' {
  interface RouteMeta {
    // Sidebar destination this route belongs to; the active item derives from it.
    destination?: Destination
    // A page that is about everything, not one workspace: the header says "All workspaces".
    workspaceScope?: 'all'
    // Kept alive across destination switches (plan D19).
    keepAlive?: boolean
    // Rendered without the app shell (the dev-only /design reference).
    bare?: boolean
    // A sign-in page: reachable without being signed in, and sent home once there is nothing to sign in to.
    public?: boolean
    // Page title segment for document.title.
    title?: string
  }
}

/** What installStaleChunkReload touches outside the router; injected so the behaviour is testable. */
export interface StaleChunkReloadDeps {
  now: () => number
  storage: Pick<Storage, 'getItem' | 'setItem'> | undefined
  navigate: (href: string) => void
  currentHref: () => string
  addWindowListener: (type: string, listener: (event: Event) => void) => void
}

// Where a new automation starts: the workspace to create it in and the playbook its task begins from (the
// `workspace` and `playbook` query of /automations/new). Either may be absent.
export interface AutomationStart {
  workspace?: string
  playbook?: string
  /** A draft card's hand-off key ("Change it"): the form takes the draft's own fields once (useDraftHandoff). */
  draft?: string
}
