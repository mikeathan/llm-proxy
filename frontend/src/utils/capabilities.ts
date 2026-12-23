import type { RouteLocationNamedRaw } from 'vue-router'
import { toAgents, toAutomations, toNetworkSettings, toReminders, toSettings, toWorkspaceSection } from '../router/routes'
import type { CapabilityFixTo, CapabilityIdea, CapabilityIdeaGroup, CapabilityItem, CapabilityLookTo, CapabilityPanel } from '../types/capabilities'

/** The words on the link beside a line that waits on the owner, by where the fix is made. */
export const CAPABILITY_FIX_LABEL: Record<CapabilityFixTo, string> = {
  workspace_grants: 'Open granted folders',
  scan_ranges: 'Open scan ranges',
  scan_profiles: 'Open scan settings',
  guardrails: 'Open guardrails',
  workspace_guardrails: 'Open this workspace’s settings',
  search: 'Open search settings',
  security: 'Open sandboxing',
  agent_tools: 'Open Agents · Tools',
}

/** The screen's own route for a fix; the server names the place, never a path. */
export function capabilityFixRoute(fixTo: CapabilityFixTo, workspace: string): RouteLocationNamedRaw {
  switch (fixTo) {
    case 'workspace_grants':
    case 'workspace_guardrails':
      return toWorkspaceSection(workspace, 'settings')
    case 'scan_ranges':
    case 'scan_profiles':
      return toNetworkSettings('scanning')
    case 'guardrails':
      return toSettings('guardrails')
    case 'search':
      return toSettings('search')
    case 'security':
      return toSettings('security')
    case 'agent_tools':
      return toAgents('tools')
  }
}

/** The screen a "worth a look" item opens. */
export function capabilityLookRoute(to: CapabilityLookTo): RouteLocationNamedRaw {
  switch (to) {
    case 'automations':
      return toAutomations()
    case 'reminders':
      return toReminders()
  }
}

/** A sentence as it is shown: one the owner has to finish ends in an ellipsis. */
export const shownSentence = (say: string): string => (say.endsWith(' ') ? `${say.trimEnd()}…` : say)

const DRAFT_TOOL_PREFIX = 'propose_'
/** What picking an idea sends to the message box: its sentence, and its tool only when that is a draft tool (as for a line, CapabilityItems). */
export const ideaPick = (i: CapabilityIdea): [text: string, tool?: string] => (i.tool?.startsWith(DRAFT_TOOL_PREFIX) ? [i.say, i.tool] : [i.say])

/** The ideas a new chat shows: the first of each group, then the second of each, until there are `count`. Each keeps its group, for the icon. */
export function homeIdeas(groups: readonly CapabilityIdeaGroup[], count: number): (CapabilityIdea & { group: string })[] {
  const out: (CapabilityIdea & { group: string })[] = []
  for (let round = 0; out.length < count && groups.some((g) => g.ideas.length > round); round++) {
    for (const g of groups) {
      const idea = g.ideas[round]
      if (idea && out.length < count) out.push({ ...idea, group: g.id })
    }
  }
  return out
}

const wordsOf = (query: string) => query.toLowerCase().split(/\s+/).filter(Boolean)
const holds = (words: string[], ...texts: (string | undefined)[]) => {
  const text = texts.join(' ').toLowerCase()
  return words.every((w) => text.includes(w))
}
const itemTexts = (i: CapabilityItem) => [i.label, i.try, i.detail, i.fix, i.note, ...(i.more ?? []).flatMap((m) => [m.say, m.note]), ...(i.sources ?? []).map((s) => s.name)]

/** The ideas and lines that hold every word typed, in any order. The name of an area or group counts for each of its own, so "network" finds that area. */
export function findCapabilities(panel: CapabilityPanel, query: string): Pick<CapabilityPanel, 'areas'> & { ideas: CapabilityIdeaGroup[] } {
  const words = wordsOf(query)
  return {
    ideas: (panel.ideas ?? []).map((g) => ({ ...g, ideas: g.ideas.filter((i) => holds(words, g.title, i.title, i.say)) })).filter((g) => g.ideas.length),
    areas: (panel.areas ?? []).map((a) => ({ ...a, items: (a.items ?? []).filter((i) => holds(words, a.title, a.summary, ...itemTexts(i))) })).filter((a) => a.items.length),
  }
}
