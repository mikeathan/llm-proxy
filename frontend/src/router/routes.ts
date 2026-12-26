import type { RouteLocationNamedRaw } from 'vue-router'
import { NETWORK_CARD_BOARD, NEWSROOM_BRIEF_BOARD, NEWSROOM_FEED_BOARD } from '../constants/dashboard'
import { MODELS_PROVIDERS_SEGMENT, ROUTE_NAMES, WORKSPACE_SECTIONS } from '../types/routes'
import type { RequirementFixSection } from '../types/netaudit'
import { PLACES_BOARD } from '../constants/places'
import type { BriefPlace } from '../types/newsroom'
import type { ActivityFilters, AgentsTab, AgentsToolsSection, AutomationStart, ModelsTab, NetworkSettingsGroup, NetworkTab, RadioTab, NewsroomTab, PlacesTab, RemindersTab, RouteSnapshot, SettingsSection, WorkspaceLocation, WorkspaceSection } from '../types/routes'

// Typed navigation targets (plan D18): the only way the app builds a route.
// Each returns a named location, so a path change touches the route table only.

const PATH_SEPARATOR = '/'

const withQuery = (to: RouteLocationNamedRaw, extra: Record<string, string>): RouteLocationNamedRaw => ({ ...to, query: { ...to.query, ...extra } })

/** The dashboard. `board` opens that board (the stack pages link to their own); without one it opens the board last used in this browser. */
export const toDashboard = (board?: string, card?: string): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.dashboard, ...(board ? { query: { board, ...(card ? { card } : {}) } } : {}) })

export const toWorkspaces = (): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.workspaces })

export const toWorkspace = (ws: string): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.workspace, params: { ws } })

/** A file inside a workspace; a nested path keeps its segments in the URL. */
export const toWorkspaceFile = (ws: string, path = ''): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.workspaceFiles,
  params: { ws, path: path.split(PATH_SEPARATOR).filter(Boolean) },
})

export const toWorkspaceAssistant = (ws: string, conversationId?: string): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.workspaceAssistant,
  params: conversationId ? { ws, conversationId } : { ws },
})

export const toWorkspaceSection = (ws: string, section: WorkspaceSection): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.workspaceSection,
  params: { ws, section },
})

export const toAutomations = (): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.automations })

// The new-automation form, optionally set up from a playbook in a workspace (the playbook library's "Create automation").
export const toAutomationNew = (start?: AutomationStart): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.automationNew,
  ...(start ? { query: { ...start } } : {}),
})

export const toAutomationRecordings = (): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.automationRecordings })

export const toAutomation = (id: string): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.automation, params: { id } })

export const toAutomationEdit = (id: string): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.automationEdit,
  params: { id },
})

/** The Network page: its Modules (the switches) and Settings. What is to be seen is on the dashboard's Network board, `toNetworkCard`. A hash scrolls to a control on the tab. */
export const toNetwork = (tab?: NetworkTab, hash?: string): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.network,
  params: tab ? { tab } : {},
  ...(hash ? { hash } : {}),
})

/** One group of the Network page's Settings tab (what to scan, watching, outside services, downloaded data, the helper). */
export const toNetworkSettings = (group: NetworkSettingsGroup): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.network, params: { tab: 'settings' }, query: { group } })

/** One card of the dashboard's Network tab (the sub-tab that holds it opens), or the tab itself. */
export const toNetworkCard = (card?: string): RouteLocationNamedRaw => toDashboard((card && NETWORK_CARD_BOARD[card]) || 'network', card)

/** The Findings card, scrolled to one finding (its key) and marked for a moment. A finding that is gone from the report says so. */
export const toFinding = (key: string): RouteLocationNamedRaw => withQuery(toNetworkCard('network-findings'), { finding: key })

/** The Radio board's Things to look at card, scrolled to one finding kind (a radio finding id) and marked for a moment. */
export const toRadioFinding = (id: string): RouteLocationNamedRaw => withQuery(toRadioCard('radio-findings'), { finding: id })

/** One device of the Devices card (its IPv4 address, or its hardware address when it has none): its row is opened and scrolled to. The query is
 * `host`, not `device`, because one board can hold both the Devices and the Findings card. */
export const toDevice = (host: string): RouteLocationNamedRaw => withQuery(toNetworkCard('network-devices'), { host })

/** The Traffic card, on one device (its address). */
export const toDeviceTraffic = (host: string): RouteLocationNamedRaw => withQuery(toNetworkCard('network-traffic'), { host })

/** The Findings card, showing the problems of one device only (its address, or the server's label for what has none, like `this-computer`). */
export const toDeviceFindings = (device: string): RouteLocationNamedRaw => withQuery(toNetworkCard('network-findings'), { device })

/** The Agents page; without a tab it opens on the activity. */
export const toAgents = (tab?: AgentsTab): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.agents,
  params: tab ? { tab } : {},
})

/** One part of Agents · Tools, and in Sources the one source open (its name, or `new` for the new-source form). */
export const toAgentsTools = (section?: AgentsToolsSection, source?: string): RouteLocationNamedRaw => ({
  ...toAgents('tools'),
  query: { ...(section ? { section } : {}), ...(section === 'sources' && source ? { source } : {}) },
})

/** A new HTTP source that starts on an address found on the network (`base`): the form opens with it and looks for its endpoints. */
export const toNewSourceAt = (base: string): RouteLocationNamedRaw => withQuery(toAgentsTools('sources', 'new'), { base })

/** The panel builder in Agents · Tools · Panels (ADR-0147): a saved panel by its id, or a new one (`new`), optionally starting on one source's read. */
export const toPanelBuilder = (panel = 'new', start?: { source: string; read?: string }): RouteLocationNamedRaw => ({
  ...toAgents('tools'),
  query: { section: 'panels', panel, ...(start ? { source: start.source, ...(start.read ? { read: start.read } : {}) } : {}) },
})

/** The Radio page; without a tab it opens on Listening. */
export const toRadio = (tab?: RadioTab): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.radio,
  params: tab ? { tab } : {},
})

/** One card of the dashboard's Radio board, or the board itself. */
export const toRadioCard = (card?: string): RouteLocationNamedRaw => toDashboard('radio', card)

/** One radio device's page, by the short id the radar shows. */
export const toRadioDevice = (id: string): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.radioDevice, params: { id } })

/** The place a requirement's fix points at: `network-scan` is the Network page's Settings tab, anything else a Settings section. */
export const toRequirementFix = (section: RequirementFixSection): RouteLocationNamedRaw =>
  section === 'network-scan' ? toNetwork('settings') : toSettings(section)

/** The Newsroom's stack page, where it is set up: Following (the page without a tab) and Settings. The brief and the feed are read on the dashboard. */
export const toNewsroom = (tab?: NewsroomTab): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.newsroom, params: tab ? { tab } : {} })

/** The Following tab on one kind: the brief's topics and editions, or the watches that alert. */
export const toFollowing = (kind: 'brief' | 'alerts'): RouteLocationNamedRaw => ({ ...toNewsroom('following'), query: { kind } })

/** The Following tab with the Follow form open, its words filled in (an alert by default, from a story). */
export const toFollow = (text = '', mode: 'brief' | 'alerts' = 'alerts'): RouteLocationNamedRaw => ({ ...toNewsroom('following'), query: { kind: mode, follow: text } })

/** The brief, at an edition and in it a section or a story when given, so a link from a card lands where it points. */
export const toBrief = (place: BriefPlace = {}): RouteLocationNamedRaw => {
  const query = Object.fromEntries(Object.entries(place).filter(([, v]) => v !== undefined).map(([k, v]) => [k, String(v)]))
  return withQuery(toDashboard(NEWSROOM_BRIEF_BOARD), query)
}

/** The feed: what the watches found, on the dashboard's Newsroom tab. */
export const toFeed = (): RouteLocationNamedRaw => toDashboard(NEWSROOM_FEED_BOARD)

/** The Places page, where the start point is set and the module switched. The map is on the dashboard. */
export const toPlaces = (tab?: PlacesTab): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.places, params: tab ? { tab } : {} })

/** The map of what is around the owner, on the dashboard; with a result it opens on what the assistant found. */
export const toAroundMe = (result?: string): RouteLocationNamedRaw => (result ? withQuery(toDashboard(PLACES_BOARD), { result }) : toDashboard(PLACES_BOARD))

/** The Reminders page; without a tab it is the list of reminders. */
export const toReminders = (tab?: RemindersTab, goal?: string): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.reminders,
  params: tab ? { tab } : {},
  // `goal` is the key of a goal a chat handed over: the page opens its new-goal form with it (composables/reminders/goalHandoff.ts).
  ...(goal ? { query: { goal } } : {}),
})

/** The Models page: every model and provider (the page without a tab), Engine or Routing. */
export const toModels = (tab?: ModelsTab): RouteLocationNamedRaw => ({ name: ROUTE_NAMES.models, params: tab ? { tab } : {} })

/** Find models with the words searched for, the open model ("owner/name") and the filters in the query; empty ones are omitted. */
export const toFindModels = (query: { q?: string; model?: string; kind?: string; size?: string } = {}): RouteLocationNamedRaw => ({
  ...toModels('find'),
  query: Object.fromEntries(Object.entries(query).filter(([, v]) => v)),
})

/** The Models page on one provider ("local" is This computer); without one, the list of providers (a screen of its own on a phone). */
export const toModelsProvider = (provider?: string): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.models,
  params: provider ? { tab: MODELS_PROVIDERS_SEGMENT, provider } : { tab: MODELS_PROVIDERS_SEGMENT },
})

/** Activity with its filters in the query; unset or empty filters are omitted. */
export const toActivity = (filters: ActivityFilters = {}): RouteLocationNamedRaw => {
  const query = Object.fromEntries(Object.entries(filters).filter(([, value]) => Boolean(value)))
  return { name: ROUTE_NAMES.activity, query }
}

export const toSettings = (section?: SettingsSection): RouteLocationNamedRaw => ({
  name: ROUTE_NAMES.settings,
  params: section ? { section } : {},
})

/** The same place in another workspace: its assistant, or its section, else its files (a file path does not carry over). */
export function toSameSectionIn(from: WorkspaceLocation, ws: string): RouteLocationNamedRaw {
  if (from.assistant) return toWorkspaceAssistant(ws)
  if (from.section) return toWorkspaceSection(ws, from.section)
  return toWorkspaceFile(ws)
}

const stringParam = (value: string | string[] | undefined): string | null =>
  typeof value === 'string' && value ? value : null

const isWorkspaceSection = (value: string | null): value is WorkspaceSection =>
  (WORKSPACE_SECTIONS as readonly (string | null)[]).includes(value)

/** Reads what a Workspaces route addresses; the inverse of the builders above. */
export function workspaceLocation(route: { name?: RouteSnapshot['name'] | null; params: RouteSnapshot['params'] }): WorkspaceLocation {
  const { params, name } = route
  const section = stringParam(params.section)
  return {
    ws: stringParam(params.ws),
    filePath: name === ROUTE_NAMES.workspaceFiles && Array.isArray(params.path) ? params.path.join(PATH_SEPARATOR) : '',
    section: name === ROUTE_NAMES.workspaceSection && isWorkspaceSection(section) ? section : null,
    assistant: name === ROUTE_NAMES.workspaceAssistant,
    conversationId: name === ROUTE_NAMES.workspaceAssistant ? stringParam(params.conversationId) : null,
  }
}
