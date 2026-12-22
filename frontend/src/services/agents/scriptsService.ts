import { API_ENDPOINTS } from '../../constants/api'
import type { ScriptBuildView, ScriptDraftCard, ScriptsAnswer, ScriptsRemoved, ScriptView } from '../../types/agentHousekeeping'
import type { PanelDef } from '../../types/panels'
import { del, get, post } from '../httpClient'

// The scripted sources (ADR-0152): the build the core runs in the background, and the scripts the owner saved. A build is found by its id, so a
// reload keeps following it; the core forgets one after 30 minutes.
export const ScriptsService = {
  list: (): Promise<ScriptsAnswer> => get<ScriptsAnswer>(API_ENDPOINTS.scripts),
  build: (id: string): Promise<ScriptBuildView> => get<ScriptBuildView>(`${API_ENDPOINTS.scriptsBuild}?id=${encodeURIComponent(id)}`),
  cancel: (id: string): Promise<void> => post<void>(API_ENDPOINTS.scriptsBuildCancel, { id }),
  /** Saves a ready build as a new script, or (with `replaces`) in place of a saved one: the id stays, so its panels keep reading it. `force` replaces even when a panel would show nothing. */
  save: (input: { build: string; title: string; source: string; read: string; replaces?: string; force?: boolean }): Promise<ScriptView> => post<ScriptView>(API_ENDPOINTS.scripts, input),
  /** Saves a ready build over MCP calls (ADR-0156). Its own route: the calls choose an MCP tool's arguments, so the shared client asks for the passphrase. The calls are never sent: the service holds them from the proposal. */
  saveWithCalls: (input: { build: string; title: string; replaces?: string; force?: boolean }): Promise<ScriptView> => post<ScriptView>(API_ENDPOINTS.scriptsCalls, input),
  /** Switches a script off or on and renames it; its id (what a panel reads by) never changes. */
  update: (id: string, change: { off?: boolean; title?: string }): Promise<ScriptView> => post<ScriptView>(API_ENDPOINTS.scriptsUpdate, { id, ...change }),
  restore: (id: string): Promise<ScriptView> => post<ScriptView>(API_ENDPOINTS.scriptsRestore, { id }),
  /** Starts a build that changes a saved script: the server sends its code and reads its data again. Nothing is replaced until the owner presses that on the card this answers. */
  change: (id: string, change: string): Promise<Omit<ScriptDraftCard, 'key' | 'conversationId' | 'workspace_id'>> => post(API_ENDPOINTS.scriptsChange, { id, change }),
  /** Runs the saved script once and drafts a panel over what it printed; nothing is saved (the owner adds the draft with the passphrase). */
  panel: (id: string): Promise<PanelDef> => post<PanelDef>(API_ENDPOINTS.scriptsPanel, { id }),
  /** Removes the scripts in one save, and the panels that showed only them; the answer says what went, so all of it can be undone. */
  remove: (ids: readonly string[]): Promise<ScriptsRemoved> => del<ScriptsRemoved>(`${API_ENDPOINTS.scripts}?${ids.map((id) => `id=${encodeURIComponent(id)}`).join('&')}`),
}
