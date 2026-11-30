import { API_ENDPOINTS } from '../../constants/api'
import type { CapabilityPanel } from '../../types/capabilities'
import { get } from '../httpClient'

/** What the assistant can do in a workspace. It only reads: widening is the owner's own step, elsewhere. */
export const CapabilityService = {
  get: (workspace: string): Promise<CapabilityPanel> =>
    get<CapabilityPanel>(`${API_ENDPOINTS.capabilities}?${new URLSearchParams({ workspace })}`),
}
