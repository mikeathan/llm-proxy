import { onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import type { CameraOptions, LngLat, Map as MapView, Marker, NavigationControl } from 'maplibre-gl'
import { placesTileUrl } from '../../services/places/placesService'
import { PLACES_PIN } from '../../constants/places'
import { boundsAround, boundsOf, metersPerPixel, placeKey } from '../../utils/places/geo'
import { paletteFrom, placesStyle } from '../../utils/places/mapStyle'
import { useTheme } from '../ui/useTheme'
import { usePictureDepth } from './usePictureDepth'
import type { GeoPoint, MapLook, MapScene, MapSight, MapSpot, MapTrip } from '../../types/places'

const FIT_PADDING = 28
/** Room for the names of a route's ends, the bar of views and the zoom buttons. */
const TRIP_PADDING = { top: 76, bottom: 56, left: 48, right: 64 }
/** How far from the map's edges a chosen place stays when the map becomes smaller: clear of the views at the top, the zoom buttons and the credits. */
const INNER = { top: 100, bottom: 48, left: 48, right: 72 }
const FIRST_ZOOM = 1.2
const MAX_ZOOM = 18.5
/** How close the map goes to a place it is sent to. */
const PLACE_ZOOM = 16.5
/** Buildings are worth seeing from here on, so 3D goes at least this close. */
const BUILDING_ZOOM = 15.3
const TILT = 55
const MAX_TILT = 75
const NOT_FOUND = 404
const FLAT: MapLook = { view: 'city', threeD: false }
const CENTRE_NAME = 'Middle of the search'

interface MapEvents {
  select: (key: string) => void
  drop: (at: GeoPoint) => void
  /** A saved place was pressed. */
  saved?: (id: number) => void
  /** The map came to rest, moved by hand or by itself. */
  sight?: (sight: MapSight) => void
}

interface MapOptions {
  cooperative?: boolean
  look?: () => MapLook
  /** How many pixels of the map's top something else floats over. */
  cover?: () => number
}

/** How far a point is outside the map's inner part, in pixels; 0 inside it. */
const pastEdge = (at: number, first: number, last: number): number => Math.min(at - first, 0) || Math.max(at - last, 0)

/** What the map's own errors carry. */
interface MapTrouble {
  error?: { status?: number }
}

/**
 * Draws a scene on a map in `host`. MapLibre is loaded here and only here, when the first map mounts. What is on the map is our own elements, whose names are
 * set as text, so nothing a map contributor wrote is ever read as markup.
 */
export function usePlacesMap(host: Ref<HTMLElement | null>, scene: () => MapScene, on: MapEvents, options: MapOptions = {}) {
  const status = ref<'loading' | 'ready' | 'unsupported'>('loading')
  /** Some of the map's files did not come. */
  const trouble = ref(false)
  /** The spot a satellite picture is looked at; null in the other views. */
  const spot = ref<MapSpot | null>(null)
  const depth = usePictureDepth()
  const theme = useTheme()
  const look = options.look ?? (() => FLAT)
  const cover = options.cover ?? (() => 0)

  let lib: typeof import('../../utils/places/maplibre') | null = null
  let map: MapView | null = null
  let gone = false
  let places = new Map<string, Marker>()
  let others: Marker[] = []
  let controls: NavigationControl | null = null
  /** The zoom 3D moved in from, to go back to. */
  let zoomBefore: number | null = null
  /** Where the map stood when a route was opened, to go back to, and the search that was drawn then. */
  let beforeTrip: { camera: CameraOptions; centre: GeoPoint | null } | null = null

  /** Now, or when the map has come to rest: moving it, or giving it other edges, would end a movement that has begun halfway. */
  function atRest(run: () => void): void {
    if (map?.isMoving()) map.once('moveend', () => atRest(run))
    else run()
  }

  /** Where the map stood before it moved to keep a place in sight; forgotten once it is moved by hand. */
  let beforeNudge: LngLat | null = null

  /** Both ends of a route are known: the map is about the way, not about what is near. */
  const underway = (trip: MapTrip | null | undefined): boolean => !!trip?.from && !!trip.to

  const style = () => {
    const s = scene()
    const centre = underway(s.trip) ? null : s.centre
    return placesStyle(paletteFrom(getComputedStyle(document.documentElement)), (layer) => placesTileUrl(window.location.origin, layer), look(), centre, s.meters, s.trip?.line)
  }

  function mark(kind: string, name: string, at: GeoPoint, press?: () => void): Marker {
    const el = document.createElement(press ? 'button' : 'span')
    el.className = `places-mark places-mark--${kind}`
    el.setAttribute('aria-label', name)
    if (press) {
      // The list beside the map holds the same places for the keyboard, so sixty dots are not sixty stops of the Tab key.
      el.setAttribute('type', 'button')
      el.tabIndex = -1
      el.addEventListener('click', (e) => {
        e.stopPropagation()
        press()
      })
    } else {
      el.setAttribute('role', 'img')
    }
    const label = document.createElement('span')
    label.className = 'places-mark-name'
    label.textContent = name
    el.append(label)
    return new lib!.Marker({ element: el }).setLngLat([at.lon, at.lat]).addTo(map!)
  }

  function drawPlaces(): void {
    if (!map) return
    for (const m of places.values()) m.remove()
    places = new Map(scene().places.map((p, i) => {
      const key = placeKey(p, i)
      return [key, mark('found', p.name || p.type, p, () => on.select(key))]
    }))
    drawSelected()
  }

  function drawOthers(): void {
    if (!map) return
    for (const m of others) m.remove()
    const s = scene()
    others = s.saved.map((p) => mark('saved', p.name, p, on.saved && (() => on.saved!(p.id))))
    if (s.focus) others.push(mark('focus', s.focus.name, s.focus))
    if (s.trip?.from) others.push(mark('centre', s.trip.from.name, s.trip.from))
    if (s.trip?.to) others.push(mark('focus', s.trip.to.name, s.trip.to))
    if (s.centre && !underway(s.trip)) others.push(mark('centre', CENTRE_NAME, s.centre))
    if (s.pin) others.push(mark('pin', PLACES_PIN, s.pin))
  }

  function drawSelected(): void {
    const key = scene().selected
    for (const [k, m] of places) m.getElement().toggleAttribute('data-on', k === key)
    const chosen = key ? places.get(key) : undefined
    if (map && chosen && !map.getBounds().contains(chosen.getLngLat())) map.easeTo({ center: chosen.getLngLat() })
  }

  /** The middle of the map is the middle of what is seen of it. */
  const coverTop = (): void => { map?.setPadding({ top: cover() }) }

  /** A panel that opens under the map takes height from it: what the panel is about stays in sight, and the map goes back when it is closed. */
  function keepInSight(): void {
    if (!map) return
    const { selected, focus, pin, trip } = scene()
    if (trip && underway(trip)) return fitTrip(trip)
    if (map.isMoving()) return atRest(keepInSight)
    const at = (selected ? places.get(selected)?.getLngLat() : undefined) ?? focus ?? pin
    if (!at) {
      if (beforeNudge) map.easeTo({ center: beforeNudge })
      beforeNudge = null
      return
    }
    const { x, y } = map.project(at)
    const { clientWidth, clientHeight } = map.getContainer()
    const by: [number, number] = [pastEdge(x, INNER.left, clientWidth - INNER.right), pastEdge(y, Math.min(cover() + INNER.top, clientHeight / 2), clientHeight - INNER.bottom)]
    if (!by[0] && !by[1]) return
    beforeNudge ??= map.getCenter()
    map.panBy(by)
  }

  function fit(animate: boolean): void {
    const s = scene()
    beforeNudge = null
    if (map && s.centre) map.fitBounds(boundsAround(s.centre, s.meters), { padding: FIT_PADDING, animate, bearing: map.getBearing() })
  }

  function fitTrip(trip: MapTrip): void {
    const box = boundsOf([trip.from!, trip.to!].map((p): [number, number] => [p.lon, p.lat]).concat(trip.line))
    if (map && box) map.fitBounds(box, { padding: TRIP_PADDING, maxZoom: PLACE_ZOOM, bearing: map.getBearing() })
  }

  /** Draws a route when it is opened, chosen or found, and puts the map back when it is closed. */
  function followTrip(trip: MapTrip | null | undefined, last: MapTrip | null | undefined): void {
    if (!map) return
    const s = scene()
    if (trip && !last) beforeTrip = { camera: { center: map.getCenter(), zoom: map.getZoom(), bearing: map.getBearing(), pitch: map.getPitch() }, centre: s.centre }
    redrawStreets()
    drawOthers()
    if (trip) {
      // A line that is asked for again leaves the map where it is until the new one is there.
      if (underway(trip) && (trip.line.length || trip.from !== last?.from || trip.to !== last?.to)) fitTrip(trip)
      return
    }
    if (beforeTrip && beforeTrip.centre === s.centre) map.easeTo(beforeTrip.camera)
    else fit(true)
    beforeTrip = null
  }

  /** Goes to the place whose panel is open, unless the search that is about to be drawn is around it. */
  function goToFocus(): void {
    const { focus, centre } = scene()
    if (!map || !focus || (centre && centre.lat === focus.lat && centre.lon === focus.lon)) return
    goTo(focus)
  }

  /** Lets the map be tilted and turned in 3D, and lays it flat with north up otherwise. */
  function tilt(animate: boolean): void {
    if (!map || !lib) return
    const { threeD } = look()
    if (controls) map.removeControl(controls)
    controls = new lib.NavigationControl({ showCompass: threeD, visualizePitch: threeD })
    map.addControl(controls, 'top-right')
    for (const part of [map.dragRotate, map.touchPitch]) part[threeD ? 'enable' : 'disable']()
    for (const part of [map.touchZoomRotate, map.keyboard]) part[threeD ? 'enableRotation' : 'disableRotation']()
    const zoom = map.getZoom()
    if (threeD) {
      zoomBefore = zoom < BUILDING_ZOOM ? zoom : null
      map.easeTo({ pitch: TILT, zoom: Math.max(zoom, BUILDING_ZOOM), animate })
      return
    }
    const untouched = zoomBefore !== null && Math.abs(zoom - BUILDING_ZOOM) < 0.01
    map.easeTo({ pitch: 0, bearing: 0, ...(untouched ? { zoom: zoomBefore! } : {}), animate })
    zoomBefore = null
  }

  function tellSight(): void {
    if (!map || !on.sight) return
    const at = map.getCenter().wrap()
    const { clientWidth, clientHeight } = map.getContainer()
    on.sight({ at: { lat: at.lat, lon: at.lng }, meters: (metersPerPixel(at.lat, map.getZoom()) * Math.min(clientWidth, clientHeight)) / 2 })
  }

  function lookAtPicture(): void {
    const at = middle()
    spot.value = map && at && look().view === 'satellite' ? { at, zoom: map.getZoom() } : null
    void depth.look(spot.value)
  }

  const redrawStreets = () => map?.setStyle(style())

  async function start(): Promise<void> {
    lib = await import('../../utils/places/maplibre')
    if (gone || !host.value) return
    try {
      map = new lib.Map({
        container: host.value, style: style(), center: [0, 25], zoom: FIRST_ZOOM, maxZoom: MAX_ZOOM, maxPitch: MAX_TILT,
        attributionControl: false, dragRotate: false, touchPitch: false, cooperativeGestures: options.cooperative === true,
      })
    } catch {
      status.value = 'unsupported'
      return
    }
    map.addControl(new lib.ScaleControl({ maxWidth: 90 }), 'bottom-left')
    // A deep satellite tile that nobody has is no trouble: the map stretches the one above it.
    map.on('error', (e) => { if ((e as MapTrouble).error?.status !== NOT_FOUND) trouble.value = true })
    map.on('moveend', tellSight)
    map.on('moveend', lookAtPicture)
    map.on('resize', keepInSight)
    map.on('movestart', (e) => { if (e.originalEvent) beforeNudge = null })
    map.on('click', (e) => {
      const at = e.lngLat.wrap()
      on.drop({ lat: at.lat, lon: at.lng })
    })
    coverTop()
    fit(false)
    tilt(false)
    drawPlaces()
    drawOthers()
    status.value = 'ready'
  }

  /** The point in the middle of the map, for dropping a pin without a pointer. */
  const middle = (): GeoPoint | null => {
    const at = map?.getCenter().wrap()
    return at ? { lat: at.lat, lon: at.lng } : null
  }

  onMounted(() => {
    start().catch(() => { status.value = 'unsupported' })
  })
  onBeforeUnmount(() => {
    gone = true
    map?.remove()
    map = null
  })

  // First of all watchers: the way back from a route begins in the same moment.
  watch(cover, () => atRest(coverTop))
  watch(() => scene().places, drawPlaces)
  watch([() => scene().saved, () => scene().pin, () => scene().centre, () => scene().focus], drawOthers)
  watch(() => scene().focus, goToFocus)
  watch(() => scene().trip, followTrip)
  watch(() => scene().selected, drawSelected)
  watch([() => scene().centre, () => scene().meters], () => {
    trouble.value = false
    redrawStreets()
    fit(true)
  })
  watch(() => look().view, () => {
    trouble.value = false
    redrawStreets()
    lookAtPicture()
  })
  watch(() => look().threeD, () => {
    redrawStreets()
    tilt(true)
  })
  // The theme's colours are on <html> once its own watcher has run.
  watch(theme.current, redrawStreets, { flush: 'post' })

  const goTo = (at: GeoPoint): void => { map?.flyTo({ center: [at.lon, at.lat], zoom: Math.max(map.getZoom(), PLACE_ZOOM) }) }

  return { status, trouble, spot, coarse: depth.coarse, middle, goTo }
}
