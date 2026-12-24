import type { FoundPlace, GeoPoint, MapSight, MapSpot, MapTile } from '../../types/places'

const EARTH_METERS = 6_371_008.8
const RING_POINTS = 72
const FULL_TURN = 360

const rad = (deg: number): number => (deg * Math.PI) / 180
const deg = (r: number): number => (r * 180) / Math.PI

/** The compass bearing from one point to another, 0 to 360 (0 is north). */
export function bearingTo(from: GeoPoint, to: GeoPoint): number {
  const dLon = rad(to.lon - from.lon)
  const y = Math.sin(dLon) * Math.cos(rad(to.lat))
  const x = Math.cos(rad(from.lat)) * Math.sin(rad(to.lat)) - Math.sin(rad(from.lat)) * Math.cos(rad(to.lat)) * Math.cos(dLon)
  return (deg(Math.atan2(y, x)) + FULL_TURN) % FULL_TURN
}

export function metersBetween(a: GeoPoint, b: GeoPoint): number {
  const dLat = rad(b.lat - a.lat)
  const dLon = rad(b.lon - a.lon)
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(rad(a.lat)) * Math.cos(rad(b.lat)) * Math.sin(dLon / 2) ** 2
  return 2 * EARTH_METERS * Math.asin(Math.min(1, Math.sqrt(h)))
}

const TILE_PIXELS = 512

/** How many metres one pixel of a flat map shows. */
export const metersPerPixel = (lat: number, zoom: number): number => (2 * Math.PI * EARTH_METERS * Math.cos(rad(lat))) / (TILE_PIXELS * 2 ** zoom)

/** The point a distance away on a bearing. */
function offset(from: GeoPoint, meters: number, bearing: number): GeoPoint {
  const d = meters / EARTH_METERS
  const lat = Math.asin(Math.sin(rad(from.lat)) * Math.cos(d) + Math.cos(rad(from.lat)) * Math.sin(d) * Math.cos(rad(bearing)))
  const lon = rad(from.lon) + Math.atan2(Math.sin(rad(bearing)) * Math.sin(d) * Math.cos(rad(from.lat)), Math.cos(d) - Math.sin(rad(from.lat)) * Math.sin(lat))
  return { lat: deg(lat), lon: deg(lon) }
}

/** A circle on the ground as a closed ring of [longitude, latitude]. */
export function ringAround(centre: GeoPoint, meters: number): [number, number][] {
  return Array.from({ length: RING_POINTS + 1 }, (_, i) => {
    const p = offset(centre, meters, ((i % RING_POINTS) * FULL_TURN) / RING_POINTS)
    return [p.lon, p.lat]
  })
}

/** The south-west and north-east corners of the square around a circle. */
export function boundsAround(centre: GeoPoint, meters: number): [[number, number], [number, number]] {
  const [north, east, south, west] = [0, 90, 180, 270].map((b) => offset(centre, meters, b)) as [GeoPoint, GeoPoint, GeoPoint, GeoPoint]
  return [[west.lon, south.lat], [east.lon, north.lat]]
}

/** The corners of the smallest box around these points, longitude first; null when there are none. */
export function boundsOf(points: readonly (readonly [number, number])[]): [[number, number], [number, number]] | null {
  if (!points.length) return null
  // No spread into Math.min: a long route has more points than a call takes arguments.
  const box: [[number, number], [number, number]] = [[Infinity, Infinity], [-Infinity, -Infinity]]
  for (const p of points) for (const axis of [0, 1] as const) {
    box[0][axis] = Math.min(box[0][axis], p[axis])
    box[1][axis] = Math.max(box[1][axis], p[axis])
  }
  return box
}

/** The key of a found place in one result: its id where it has one, and its position in the list, since two entries can share an id. */
export const placeKey = (p: FoundPlace, index: number): string => `${p.id ?? ''}#${index}`

const OSM_KINDS: Readonly<Record<string, string>> = { n: 'node', w: 'way', r: 'relation' }

/** The place's page on openstreetmap.org, or null when its id is not one. */
export function osmLink(id: string | undefined): string | null {
  const m = /^([nwr])(\d+)$/.exec(id ?? '')
  return m ? `https://www.openstreetmap.org/${OSM_KINDS[m[1]!]}/${m[2]}` : null
}

/** The way to a place on openstreetmap.org. */
export const directionsLink = (to: GeoPoint): string => `https://www.openstreetmap.org/directions?to=${to.lat.toFixed(5)}%2C${to.lon.toFixed(5)}`

/** Google's zoom counts tiles of 256 pixels and ours of 512, so the same closeness is one more there. */
const GOOGLE_ZOOM_AHEAD = 1

/** The same spot in the satellite view of Google Maps, as its Maps URLs ask; no key is needed. */
export const googleSatelliteLink = ({ at, zoom }: MapSpot): string =>
  `https://www.google.com/maps/@?api=1&map_action=map&center=${at.lat.toFixed(5)}%2C${at.lon.toFixed(5)}&zoom=${Math.round(zoom) + GOOGLE_ZOOM_AHEAD}&basemap=satellite`

/** The square of the map a point is in. */
export function tileAt(at: GeoPoint, z: number): MapTile {
  const squares = 2 ** z
  const within = (share: number): number => Math.min(squares - 1, Math.max(0, Math.floor(share * squares)))
  return { z, x: within((at.lon + 180) / FULL_TURN), y: within((1 - Math.asinh(Math.tan(rad(at.lat))) / Math.PI) / 2) }
}

const MOVED_SHARE = 0.4
const GROWN = 2
const STEP_METERS = 100
/** Beyond this a search of what is in sight would cover only a speck in its middle. */
const WIDEST_SIGHT = 25_000

/** Whether the map was moved or zoomed so far from what was searched that searching what is in sight gives something new. */
export function worthSearching(centre: GeoPoint | null, meters: number, sight: MapSight): boolean {
  if (sight.meters > WIDEST_SIGHT) return false
  if (!centre) return true
  return metersBetween(centre, sight.at) > meters * MOVED_SHARE || sight.meters > meters * GROWN || sight.meters < meters / GROWN
}

/** The circle to search for what is in sight, within what a search takes. */
export const searchReach = (meters: number, most: number): number => Math.min(most, Math.max(2 * STEP_METERS, Math.round(meters / STEP_METERS) * STEP_METERS))

const MAX_LAT = 85
const MAX_LON = 180

/** A position typed as "51.5007, -0.1246", or null when it is none. */
export function pointFrom(text: string): GeoPoint | null {
  const m = /^\s*(-?\d{1,2}(?:\.\d+)?)(?:\s*[,;]\s*|\s+)(-?\d{1,3}(?:\.\d+)?)\s*$/.exec(text)
  if (!m) return null
  const at = { lat: Number(m[1]), lon: Number(m[2]) }
  return Math.abs(at.lat) <= MAX_LAT && Math.abs(at.lon) <= MAX_LON ? at : null
}
