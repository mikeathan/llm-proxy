import { onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import type { Map as MapView, Marker } from 'maplibre-gl'
import { placesTileUrl } from '../../services/places/placesService'
import { PLACES_PIN } from '../../constants/places'
import { boundsAround, placeKey } from '../../utils/places/geo'
import { paletteFrom, placesStyle } from '../../utils/places/mapStyle'
import { useTheme } from '../ui/useTheme'
import type { GeoPoint, MapScene } from '../../types/places'

const TILE_ZOOM = 14
const FIT_PADDING = 28
const FIRST_ZOOM = 1.2
const MAX_ZOOM = 18
const CENTRE_NAME = 'Middle of the search'

interface MapEvents {
  select: (key: string) => void
  drop: (at: GeoPoint) => void
}

/**
 * Draws a scene on a map in `host`. MapLibre is loaded here and only here, when the first map mounts. What is on the map is our own elements, whose names are
 * set as text, so nothing a map contributor wrote is ever read as markup.
 */
export function usePlacesMap(host: Ref<HTMLElement | null>, scene: () => MapScene, on: MapEvents, options: { cooperative?: boolean } = {}) {
  const status = ref<'loading' | 'ready' | 'unsupported'>('loading')
  /** Some of the map's files did not come. */
  const trouble = ref(false)
  const theme = useTheme()

  let lib: typeof import('../../utils/places/maplibre') | null = null
  let map: MapView | null = null
  let gone = false
  let places = new Map<string, Marker>()
  let others: Marker[] = []

  const style = () => {
    const s = scene()
    return placesStyle(paletteFrom(getComputedStyle(document.documentElement)), placesTileUrl(window.location.origin), TILE_ZOOM, s.centre, s.meters)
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
    others = s.saved.map((p) => mark('saved', p.name, p))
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
    if (map && s.centre) map.fitBounds(boundsAround(s.centre, s.meters), { padding: FIT_PADDING, animate })
  }

  const redrawStreets = () => map?.setStyle(style())

  async function start(): Promise<void> {
    lib = await import('../../utils/places/maplibre')
    if (gone || !host.value) return
    try {
      map = new lib.Map({
        container: host.value, style: style(), center: [0, 25], zoom: FIRST_ZOOM, maxZoom: MAX_ZOOM,
        attributionControl: false, dragRotate: false, pitchWithRotate: false, touchPitch: false, cooperativeGestures: options.cooperative === true,
      })
    } catch {
      status.value = 'unsupported'
      return
    }
    map.touchZoomRotate.disableRotation()
    map.addControl(new lib.NavigationControl({ showCompass: false }), 'top-right')
    map.addControl(new lib.ScaleControl({ maxWidth: 90 }), 'bottom-left')
    map.on('error', () => { trouble.value = true })
    map.on('click', (e) => {
      const at = e.lngLat.wrap()
      on.drop({ lat: at.lat, lon: at.lng })
    })
    fit(false)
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
  watch([() => scene().saved, () => scene().pin, () => scene().centre], drawOthers)
  watch(() => scene().selected, drawSelected)
  watch([() => scene().centre, () => scene().meters], () => {
    trouble.value = false
    redrawStreets()
    fit(true)
  })
  // The theme's colours are on <html> once its own watcher has run.
  watch(theme.current, redrawStreets, { flush: 'post' })

  return { status, trouble, middle }
}
