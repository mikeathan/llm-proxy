import type { RouteLocationNamedRaw } from 'vue-router'
import { toAgents, toAutomations, toNetworkSettings, toReminders, toSettings, toWorkspaceSection } from '../router/routes'
import type { CapabilityFixTo, CapabilityLookTo } from '../types/capabilities'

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
