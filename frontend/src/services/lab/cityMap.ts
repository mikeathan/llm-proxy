import { CITY_FEW, CITY_NOT_FOUND, CITY_NOT_READ, CITY_PLACE_MAX } from '../../constants/lab'
import type { CityFound, CityPlan } from '../../types/lab/city'
import { errorMessage } from '../../utils/errors'
import { mapSquares, planOf, waterSquares } from '../../utils/lab/cityTiles'
import { climateAt } from '../../utils/lab/cityClimate'
import { heightSquares, highOf, landOfMap, landSquares, riseOfMap } from '../../utils/lab/cityLand'
import type { HeightTile } from '../../types/lab/city'
import type { GeoPoint, MapLayer, MapTile } from '../../types/places'
import { apiFetch } from '../httpClient'
import { failureReason } from '../failureReason'
import { PlacesService, placesTileUrl } from '../places/placesService'

// The map of the real place an experiment names (ADR-0192). The place is read from the finished code, as one plain text, before the frame starts: the frame
// has no way to ask for one. It is looked up by its name alone, never near the owner, through this service's own map (ADR-0178), and the frame is handed
// shapes in metres. Whatever goes wrong, the experiment runs all the same, in an invented city, and the page says why.

const ASKS = /\bfx\s*\.\s*city\s*\(/
const PLACE = /\bplace\s*:\s*(?:'([^'\\\n]*)'|"([^"\\\n]*)"|`([^`\\\n$]*)`)/
/** The options of the call end here at the latest, and a map that takes longer is not waited for. */
const OPTIONS = 600
const PATIENCE_MS = 25_000
/** Fewer than this is a map with nothing to show. */
const FEW = 25

/** The place a page's city is to be, or nothing for an invented one. */
export function placeIn(code: string): string {
  const at = ASKS.exec(code)
  if (!at) return ''
  const call = code.slice(at.index, at.index + OPTIONS).split(/\}\s*\)/)[0]!
  if (/^[^()]*\([^,()]*\)/.test(call)) return ''
  // The options may stand in a variable of their own instead, anywhere on the page.
  const found = PLACE.exec(/^[^()]*\([^,)]*,\s*\{/.test(call) ? call : code)
  const place = (found?.[1] ?? found?.[2] ?? found?.[3] ?? '').trim()
  return place.length <= CITY_PLACE_MAX ? place : ''
}

async function tilesOf(layer: MapLayer, squares: readonly MapTile[]) {
  const url = placesTileUrl('', layer)
  return Promise.all(squares.map(async (square) => {
    const res = await apiFetch(url.replace('{z}', String(square.z)).replace('{x}', String(square.x)).replace('{y}', String(square.y)))
    if (!res.ok) throw await failureReason(res, 'read the map')
    return { square, body: res.status === 204 ? new Uint8Array() : new Uint8Array(await res.arrayBuffer()) }
  }))
}

/** A square of heights from its picture: red, green and blue hold the metres above the sea (terrarium). */
async function heightsOf({ square, body }: { square: MapTile; body: Uint8Array }): Promise<HeightTile> {
  const picture = await createImageBitmap(new Blob([body as BlobPart]), { colorSpaceConversion: 'none', premultiplyAlpha: 'none' })
  const side = picture.width
  const pen = new OffscreenCanvas(side, side).getContext('2d', { willReadFrequently: true })!
  pen.drawImage(picture, 0, 0)
  picture.close()
  const { data } = pen.getImageData(0, 0, side, side)
  const metres = new Float32Array(side * side)
  for (let i = 0; i < metres.length; i++) metres[i] = data[4 * i]! * 256 + data[4 * i + 1]! + data[4 * i + 2]! / 256 - 32768
  return { square, side, metres }
}

/** The country round the city and how high it lies, or null: without it the city still has its own streets, and what lies round it is made up. */
async function countryOf(at: GeoPoint) {
  let high = 0
  try {
    const hills = tilesOf('terrain', heightSquares(at))
      .then((tiles) => Promise.all(tiles.filter((t) => t.body.length).map(heightsOf)))
      .then((tiles) => { high = highOf(at, tiles); return riseOfMap(at, tiles) })
      .catch((e) => { console.warn('The Lab: no heights of the country round the city', e); return null })
    const [tiles, rise] = await Promise.all([tilesOf('streets', landSquares(at)), hills])
    return { land: landOfMap(at, tiles, rise), high }
  } catch (e) {
    console.warn('The Lab: no map of the country round the city', e)
    return { land: null, high }
  }
}

async function read(place: string): Promise<CityFound> {
  const [found] = await PlacesService.names(place, null)
  if (!found) return { plan: null, label: '', note: CITY_NOT_FOUND(place) }
  const at = { lat: found.lat, lon: found.lon }
  const tiles = await tilesOf('streets', [...mapSquares(at), ...waterSquares(at)])
  const plan: CityPlan = planOf(at, tiles)
  const label = found.where ? `${found.name}, ${found.where}` : found.name
  if (plan.parts.length < FEW) return { plan: null, label: '', note: CITY_FEW(label) }
  const { land, high } = await countryOf(at)
  if (land) plan.land = land
  Object.assign(plan, climateAt(at, high))
  return { plan, label, note: '' }
}

const kept = new Map<string, CityFound>()

/** The city an experiment's code asks for by name, or null when it names none. It never throws. */
export async function loadCity(code: string): Promise<CityFound | null> {
  const place = placeIn(code)
  if (!place) return null
  const known = kept.get(place)
  if (known) return known
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    const late = new Promise<never>((_ok, fail) => { timer = setTimeout(() => fail(new Error('it took too long')), PATIENCE_MS) })
    const found = await Promise.race([read(place), late])
    // One city is some megabytes: only the last is kept, for the versions of one experiment.
    kept.clear()
    kept.set(place, found)
    return found
  } catch (e) {
    return { plan: null, label: '', note: CITY_NOT_READ(place, errorMessage(e, 'the map gave no answer')) }
  } finally {
    clearTimeout(timer)
  }
}
