// The Places stack: what is around the owner, on a map (ADR-0178). These mirror /admin/api/places.

export interface GeoPoint {
  lat: number
  lon: number
}

/** A place the owner keeps, or their start point (id 0). */
export interface PlacesPin extends GeoPoint {
  id: number
  name: string
  /** The entry in OpenStreetMap it was saved from. */
  place?: string
  note?: string
  group?: string
  favourite?: boolean
}

/** What the owner writes about a saved place. */
export interface PinWords {
  name: string
  note: string
  group: string
  favourite: boolean
}

export interface PlacesKind {
  id: string
  label: string
  /** The heading it is listed under. */
  group: string
}

/** One quick search of the owner's row: a kind's id, or words of their own. */
export interface PlacesQuick {
  what: string
  label: string
}

export interface PlacesNeed {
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
  quick: PlacesQuick[]
  needs: PlacesNeed[]
  max_meters: number
  max_zoom: number
}

/** What a place's opening hours say of this moment. */
export interface OpenNow {
  open: boolean
  /** The next change by the clock of the place: "17:00" or "Mon 09:00". */
  until?: string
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
  /** These three are there once the entries of the places were read. */
  now?: OpenNow
  cuisine?: string
  offers?: string[]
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
  needs?: string[]
  checked?: boolean
}

/** A place found by its name. */
export interface NamedPlace extends GeoPoint {
  name: string
  where?: string
  id?: string
  type?: string
}

export interface PlaceFact {
  label: string
  value: string
}

/** What is known of one place. */
export interface PlaceDetails extends GeoPoint {
  id: string
  name: string
  type: string
  address?: string
  phone?: string
  website?: string
  menu?: string
  hours?: string
  now?: OpenNow
  facts?: PlaceFact[]
  about?: { text: string; page: string }
  photo?: { id?: string; credit: string; license: string; page: string }
  /** The day somebody last confirmed the entry. */
  checked?: string
  note?: string
}

/** The place whose panel is open: found, searched for by name, or saved. */
export interface PlaceSubject extends GeoPoint {
  /** Its id in OpenStreetMap; without one only what is on the page already is known. */
  id?: string
  name: string
  type: string
  meters?: number
}

/** How to travel. */
export type TravelBy = 'walk' | 'cycle' | 'drive'

/** One end of a route, and which one it is. */
export interface RouteEnd extends GeoPoint {
  name: string
}
export type RouteEndId = 'from' | 'to'

export interface DirectionsQuery {
  from: GeoPoint
  to: GeoPoint
  by: TravelBy
}

export interface DirectionsStep {
  text: string
  /** How far it is until the next step. */
  meters: number
  at: GeoPoint
}

/** The way from one point to another, without traffic. */
export interface Directions {
  by: TravelBy
  meters: number
  seconds: number
  /** The points of the way, longitude first. */
  line: [number, number][]
  steps: DirectionsStep[]
  notes?: string[]
}

/** What the map draws of a route: its ends as far as they are chosen, and the way between them once it is known. */
export interface MapTrip {
  from: RouteEnd | null
  to: RouteEnd | null
  line: [number, number][]
}

export type MapLayer = 'streets' | 'terrain' | 'satellite'

/** An area of the map kept on this computer. */
export interface MapArea extends GeoPoint {
  id: number
  name: string
  meters: number
  layers: MapLayer[]
  state: 'waiting' | 'loading' | 'kept' | 'stopped'
  note?: string
  tiles: number
  bytes: number
  kept?: string
  done?: number
  total?: number
}

export interface MapStorage {
  cache_bytes: number
  limit_mb: number
  area_bytes: number
  area_limit: number
  areas: MapArea[]
}

export interface MapAreaRequest extends GeoPoint {
  name: string
  meters: number
  layers: MapLayer[]
}

export interface PlacesQuery extends GeoPoint {
  what: string
  around: string
  meters: number
  needs?: string[]
  /** Reads the entries of the places, for their opening hours, even when nothing is needed. */
  check?: boolean
}

/** Where a look around starts, and how the page came to it. */
export interface PlacesCentre {
  point: GeoPoint
  name: string
  from: 'here' | 'start' | 'place' | 'pin' | 'result' | 'area'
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
  /** Rail lines and stops, where the map is about them. */
  transit: string
  hillShadow: string
  hillLight: string
  /** Names over a picture from above: the lighter and the darker of the theme's two extremes, in every theme. */
  photoText: string
  photoHalo: string
}

export type MapViewId = 'city' | 'transit' | 'terrain' | 'satellite'

/** What the owner looks at the map as. */
export interface MapLook {
  view: MapViewId
  threeD: boolean
}

/** The part of the map in sight after the owner moved it. */
export interface MapSight {
  at: GeoPoint
  /** How far it reaches from its middle to the nearer edge. */
  meters: number
}

/** What stands in the middle of the map, and how close it is. */
export interface MapSpot {
  at: GeoPoint
  zoom: number
}

/** One square of the map, as its servers number them. */
export interface MapTile {
  z: number
  x: number
  y: number
}

/** What the map draws besides the streets. */
export interface MapScene {
  centre: GeoPoint | null
  meters: number
  places: FoundPlace[]
  saved: PlacesPin[]
  pin: GeoPoint | null
  selected: string | null
  /** A place whose panel is open and that is not one of `places`: the map goes to it and names it. */
  focus?: (GeoPoint & { name: string }) | null
  /** The route that is looked at, while its view is open. */
  trip?: MapTrip | null
}

/** A map the assistant showed in a chat: the id of the kept result and nothing about where it is. */
export interface PlacesMapCard {
  key: string
  conversationId: string
  id: string
}
