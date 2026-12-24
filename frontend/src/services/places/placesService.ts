import type { Directions, DirectionsQuery, GeoPoint, MapArea, MapAreaRequest, MapLayer, MapStorage, MapTile, NamedPlace, PinWords, PlaceDetails, PlacesPin, PlacesQuery, PlacesQuick, PlacesResult, PlacesState } from '../../types/places'
import { apiFetch } from '../httpClient'
import { failureReason } from '../failureReason'

const BASE = '/admin/api/places'
const JSON_HEADERS = { 'Content-Type': 'application/json' }

/** The address of the map's tiles; MapLibre fills in the numbers. It is absolute because the map reads it from a worker. */
export const placesTileUrl = (origin: string, layer: MapLayer): string => `${origin}${BASE}/tiles/${layer}/{z}/{x}/{y}`

/** The address of a place's picture, which this service fetched. */
export const placePhotoUrl = (id: string): string => `${BASE}/photos/${encodeURIComponent(id)}`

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

  static save(point: GeoPoint, name: string, more: Partial<Omit<PlacesPin, 'id'>> = {}): Promise<PlacesPin> {
    return send('/pins', 'save the place', 'POST', { ...more, name, ...point })
  }

  static change(id: number, words: PinWords): Promise<PlacesPin> {
    return send(`/pins/${id}`, 'change the saved place', 'PUT', words)
  }

  static details(id: string): Promise<PlaceDetails> {
    return send('/details', 'read about the place', 'POST', { id })
  }

  static directions(query: DirectionsQuery): Promise<Directions> {
    return send('/directions', 'find a route', 'POST', query)
  }

  /** Replaces the row of quick searches; an empty one goes back to the first row. */
  static async setQuick(quick: readonly PlacesQuick[]): Promise<PlacesQuick[]> {
    return (await send<{ quick: PlacesQuick[] }>('/quick', 'change the quick searches', 'PUT', { quick })).quick
  }

  static storage(): Promise<MapStorage> {
    return send('/storage', 'read what the map takes', 'GET')
  }

  /** Whether there is a satellite picture this close. Only a plain "there is none" counts as no: a failure says nothing about the picture. */
  static async hasPicture({ z, x, y }: MapTile): Promise<boolean> {
    return (await apiFetch(`${BASE}/tiles/satellite/${z}/${x}/${y}`)).status !== 404
  }

  static async setLimit(limitMb: number): Promise<void> {
    await send('/storage', 'change the limit', 'PUT', { limit_mb: limitMb })
  }

  static async clearCache(): Promise<void> {
    await send('/storage/cache', 'clear the kept map', 'DELETE')
  }

  static guess(area: MapAreaRequest): Promise<{ tiles: number; bytes: number }> {
    return send('/storage/guess', 'size the area', 'POST', area)
  }

  static async saveArea(area: MapAreaRequest): Promise<void> {
    await send<MapArea>('/areas', 'save the area', 'POST', area)
  }

  static async updateArea(id: number): Promise<void> {
    await send(`/areas/${id}/again`, 'update the area', 'POST')
  }

  static async removeArea(id: number): Promise<void> {
    await send(`/areas/${id}`, 'remove the area', 'DELETE')
  }

  static async remove(id: number): Promise<void> {
    await send(`/pins/${id}`, 'remove the place', 'DELETE')
  }
}
