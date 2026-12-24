import { API_ENDPOINTS } from '../constants/api'
import { del, get, post } from './httpClient'
import type { ModelTuneView, ModelValues, TuneKind } from '../types/modelTune'

export const ModelTuneService = {
  /** What a saved local model runs with and who decides each setting. */
  values: (name: string): Promise<ModelValues> => get<ModelValues>(`${API_ENDPOINTS.models}/values?${new URLSearchParams({ name })}`),
  /** The last tune of a local model and everything measured of it. */
  tune: (name: string): Promise<ModelTuneView> => get<ModelTuneView>(`${API_ENDPOINTS.models}/tune?${new URLSearchParams({ name })}`),
  /** limitMinutes is for a full tune; a quick one has its own. */
  startTune: (name: string, kind: TuneKind, limitMinutes?: number): Promise<unknown> => post(`${API_ENDPOINTS.models}/tune`, { name, kind, limit_minutes: limitMinutes }),
  stopTune: (name: string): Promise<unknown> => del(`${API_ENDPOINTS.models}/tune?${new URLSearchParams({ name })}`),
}
