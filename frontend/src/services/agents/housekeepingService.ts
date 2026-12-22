import { API_ENDPOINTS } from '../../constants/api'
import type { ChangeEntry, ChangesAnswer, IdleAnswer, IdleKind, UndoAnswer, ValueWatch, WatchesAnswer } from '../../types/agentHousekeeping'
import { del, get, post, put } from '../httpClient'

// The change ledger, idle items and value watches of Agents · Tools (ADR-0110). Undo, keep and every watch change need the passphrase again;
// the shared HTTP client asks for it. Listing needs nothing more.
export const ChangesService = {
  list: (): Promise<ChangesAnswer> => get<ChangesAnswer>(API_ENDPOINTS.agentChanges),
  /** Reverses one change (named by its time, kind and name), when it is the latest of its item and the item is still as it left it. */
  undo: (change: Pick<ChangeEntry, 'at' | 'kind' | 'name'>): Promise<UndoAnswer> => post<UndoAnswer>(API_ENDPOINTS.agentUndo, { at: change.at, kind: change.kind, name: change.name }),
  /** Deletes a removed item for good: nothing can restore it. */
  forget: (kind: ChangeEntry['kind'], name: string): Promise<void> => del<void>(`${API_ENDPOINTS.agentChanges}?kind=${encodeURIComponent(kind)}&name=${encodeURIComponent(name)}`),
}

export const IdleService = {
  list: (): Promise<IdleAnswer> => get<IdleAnswer>(API_ENDPOINTS.agentKeep),
  keep: (kind: IdleKind, name: string, keep: boolean): Promise<unknown> => post<unknown>(API_ENDPOINTS.agentKeep, { kind, name, keep }),
}

export const WatchesService = {
  list: (): Promise<WatchesAnswer> => get<WatchesAnswer>(API_ENDPOINTS.agentWatches),
  add: (watch: ValueWatch): Promise<ValueWatch> => post<ValueWatch>(API_ENDPOINTS.agentWatches, watch),
  change: (watch: ValueWatch): Promise<ValueWatch> => put<ValueWatch>(API_ENDPOINTS.agentWatches, watch),
  remove: (id: string): Promise<void> => del<void>(`${API_ENDPOINTS.agentWatches}?id=${encodeURIComponent(id)}`),
}
