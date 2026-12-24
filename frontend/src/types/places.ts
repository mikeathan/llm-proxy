// The Places stack: what is around the owner, on a map (ADR-0178). These mirror /admin/api/places.

export interface GeoPoint {
  lat: number
  lon: number
}

/** A place the owner keeps, or their start point (id 0). */
export interface PlacesPin extends GeoPoint {
  id: number
  name: string
}

export interface PlacesKind {
  id: string
  label: string
}

export interface PlacesState {
  enabled: boolean
  /** The position the browser gave, while the server remembers it. */
  here?: GeoPoint
  start?: PlacesPin
  pins: PlacesPin[]
  kinds: PlacesKind[]
  max_meters: number
  max_zoom: number
}

/** One thing found around the centre. */
export interface FoundPlace extends GeoPoint {
  /** Its id in OpenStreetMap: n, w or r and a number. */
  id?: string
  name: string
  /** The English name where it differs. */
  english?: string
  type: string
  meters: number
  direction: string
}

/** One look around, kept by the server for a day. */
export interface PlacesResult {
  id: string
  what: string
  kind?: string
  center: GeoPoint
  around: string
  meters: number
  places: FoundPlace[]
  total: number
  notes?: string[]
}

/** A place found by its name. */
export interface NamedPlace extends GeoPoint {
  name: string
  where?: string
}

export interface PlacesQuery extends GeoPoint {
  what: string
  around: string
  meters: number
}

/** Where a look around starts, and how the page came to it. */
export interface PlacesCentre {
  point: GeoPoint
  name: string
  from: 'here' | 'start' | 'place' | 'pin' | 'result'
}

/** Why the browser gave no position. */
export type PositionProblem = 'insecure' | 'unsupported' | 'denied' | 'unavailable' | 'timeout'

export type PositionAnswer = { ok: true; point: GeoPoint } | { ok: false; problem: PositionProblem }

/** The colours of the map, taken from the theme's tokens, as CSS colours. */
export interface MapPalette {
  land: string
  green: string
  water: string
  building: string
  road: string
  roadMajor: string
  rail: string
  line: string
  text: string
  textStrong: string
  halo: string
  shade: string
  ring: string
}

/** What the map draws besides the streets. */
export interface MapScene {
  centre: GeoPoint | null
  meters: number
  places: FoundPlace[]
  saved: PlacesPin[]
  pin: GeoPoint | null
  selected: string | null
}

/** A map the assistant showed in a chat: the id of the kept result and nothing about where it is. */
export interface PlacesMapCard {
  key: string
  conversationId: string
  id: string
}
