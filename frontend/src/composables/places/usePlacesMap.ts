import { onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import type { Map as MapView, Marker, NavigationControl } from 'maplibre-gl'
import { placesTileUrl } from '../../services/places/placesService'
import { PLACES_PIN } from '../../constants/places'
import { boundsAround, metersPerPixel, placeKey } from '../../utils/places/geo'
import { paletteFrom, placesStyle } from '../../utils/places/mapStyle'
import { useTheme } from '../ui/useTheme'
import { usePictureDepth } from './usePictureDepth'
import type { GeoPoint, MapLook, MapScene, MapSight, MapSpot } from '../../types/places'

const FIT_PADDING = 28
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
}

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

  let lib: typeof import('../../utils/places/maplibre') | null = null
  let map: MapView | null = null
  let gone = false
  let places = new Map<string, Marker>()
  let others: Marker[] = []
  let controls: NavigationControl | null = null
  /** The zoom 3D moved in from, to go back to. */
  let zoomBefore: number | null = null

  const style = () => {
    const s = scene()
    return placesStyle(paletteFrom(getComputedStyle(document.documentElement)), (layer) => placesTileUrl(window.location.origin, layer), look(), s.centre, s.meters)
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
    if (s.centre) others.push(mark('centre', CENTRE_NAME, s.centre))
    if (s.pin) others.push(mark('pin', PLACES_PIN, s.pin))
  }

  function drawSelected(): void {
    const key = scene().selected
    for (const [k, m] of places) m.getElement().toggleAttribute('data-on', k === key)
    const chosen = key ? places.get(key) : undefined
    if (map && chosen && !map.getBounds().contains(chosen.getLngLat())) map.easeTo({ center: chosen.getLngLat() })
  }

  function fit(animate: boolean): void {
    const s = scene()
    if (map && s.centre) map.fitBounds(boundsAround(s.centre, s.meters), { padding: FIT_PADDING, animate, bearing: map.getBearing() })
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
    map.on('click', (e) => {
      const at = e.lngLat.wrap()
      on.drop({ lat: at.lat, lon: at.lng })
    })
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

  watch(() => scene().places, drawPlaces)
  watch([() => scene().saved, () => scene().pin, () => scene().centre, () => scene().focus], drawOthers)
  watch(() => scene().focus, goToFocus)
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
