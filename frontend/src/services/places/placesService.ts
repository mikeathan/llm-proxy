import type { GeoPoint, NamedPlace, PlacesPin, PlacesQuery, PlacesResult, PlacesState } from '../../types/places'
import { apiFetch } from '../httpClient'
import { failureReason } from '../failureReason'

const BASE = '/admin/api/places'
const JSON_HEADERS = { 'Content-Type': 'application/json' }

/** The address of the map's tiles; MapLibre fills in the numbers. It is absolute because the map reads it from a worker. */
export const placesTileUrl = (origin: string): string => `${origin}${BASE}/tiles/{z}/{x}/{y}`

async function send<T>(path: string, doing: string, method: string, body?: unknown): Promise<T> {
  const res = await apiFetch(`${BASE}${path}`, { method, ...(body === undefined ? {} : { headers: JSON_HEADERS, body: JSON.stringify(body) }) })
  if (!res.ok) throw await failureReason(res, doing)
  return (res.status === 204 ? undefined : await res.json()) as T
}

// A position is always in a body, never in an address, so it is in no log.
export class PlacesService {
  static state(): Promise<PlacesState> {
    return send('', 'read the saved places', 'GET')
  }

  static find(query: PlacesQuery): Promise<PlacesResult> {
    return send('/find', 'look around', 'POST', query)
  }

  static result(id: string): Promise<PlacesResult> {
    return send(`/results/${encodeURIComponent(id)}`, 'open the map', 'GET')
  }

  static async names(text: string, near: GeoPoint | null): Promise<NamedPlace[]> {
    const found = await send<{ places: NamedPlace[] | null }>('/names', 'search for the place', 'POST', { text, ...(near ? { near } : {}) })
    return found.places ?? []
  }

  /** Tells the server where the owner is; it keeps it in memory for half an hour, for the assistant to use. */
  static async setHere(point: GeoPoint): Promise<void> {
    await send('/here', 'use your location', 'POST', point)
  }

  static async forgetHere(): Promise<void> {
    await send('/here', 'forget your location', 'DELETE')
  }

  static setStart(point: GeoPoint, name: string): Promise<PlacesPin> {
    return send('/start', 'save the start point', 'PUT', { name, ...point })
  }

  static async clearStart(): Promise<void> {
    await send('/start', 'remove the start point', 'DELETE')
  }

  static save(point: GeoPoint, name: string): Promise<PlacesPin> {
    return send('/pins', 'save the place', 'POST', { name, ...point })
  }

  static async remove(id: number): Promise<void> {
    await send(`/pins/${id}`, 'remove the place', 'DELETE')
  }
}
