import { API_ENDPOINTS } from '../../constants/api'
import type { ScriptBuildView, ScriptsAnswer, ScriptView } from '../../types/agentHousekeeping'
import { del, get, post } from '../httpClient'

// The scripted sources (ADR-0152): the build the core runs in the background, and the scripts the owner saved. A build is found by its id, so a
// reload keeps following it; the core forgets one after 30 minutes.
export const ScriptsService = {
  list: (): Promise<ScriptsAnswer> => get<ScriptsAnswer>(API_ENDPOINTS.scripts),
  build: (id: string): Promise<ScriptBuildView> => get<ScriptBuildView>(`${API_ENDPOINTS.scriptsBuild}?id=${encodeURIComponent(id)}`),
  cancel: (id: string): Promise<void> => post<void>(API_ENDPOINTS.scriptsBuildCancel, { id }),
  save: (input: { build: string; title: string; source: string; read: string }): Promise<ScriptView> => post<ScriptView>(API_ENDPOINTS.scripts, input),
  restore: (id: string): Promise<ScriptView> => post<ScriptView>(API_ENDPOINTS.scriptsRestore, { id }),
  remove: (id: string): Promise<void> => del<void>(`${API_ENDPOINTS.scripts}?id=${encodeURIComponent(id)}`),
}
