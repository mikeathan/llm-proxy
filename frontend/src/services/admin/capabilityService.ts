import { API_ENDPOINTS } from '../../constants/api'
import type { CapabilityPanel } from '../../types/capabilities'
import { get } from '../httpClient'

/**
 * What the assistant can do in a workspace, for the agent profile the chat runs with (empty is the default). It only reads: widening is the
 * owner's own step, elsewhere.
 */
export const CapabilityService = {
  get: (workspace: string, profile = ''): Promise<CapabilityPanel> =>
    get<CapabilityPanel>(`${API_ENDPOINTS.capabilities}?${new URLSearchParams(profile ? { workspace, profile } : { workspace })}`),
}
