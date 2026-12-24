import type { FoundPlace, GeoPoint } from '../../types/places'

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

/** The key of a found place in one result: its id where it has one, and its position in the list, since two entries can share an id. */
export const placeKey = (p: FoundPlace, index: number): string => `${p.id ?? ''}#${index}`

const OSM_KINDS: Readonly<Record<string, string>> = { n: 'node', w: 'way', r: 'relation' }

/** The place's page on openstreetmap.org, or null when its id is not one. */
export function osmLink(id: string | undefined): string | null {
  const m = /^([nwr])(\d+)$/.exec(id ?? '')
  return m ? `https://www.openstreetmap.org/${OSM_KINDS[m[1]!]}/${m[2]}` : null
}
