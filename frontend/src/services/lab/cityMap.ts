import { CITY_FEW, CITY_NOT_FOUND, CITY_NOT_READ, CITY_PLACE_MAX } from '../../constants/lab'
import type { CityFound, CityPlan } from '../../types/labCity'
import { errorMessage } from '../../utils/errors'
import { mapSquares, planOf, waterSquares } from '../../utils/lab/cityTiles'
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

async function read(place: string): Promise<CityFound> {
  const [found] = await PlacesService.names(place, null)
  if (!found) return { plan: null, label: '', note: CITY_NOT_FOUND(place) }
  const at = { lat: found.lat, lon: found.lon }
  const url = placesTileUrl('', 'streets')
  const tiles = await Promise.all([...mapSquares(at), ...waterSquares(at)].map(async (square) => {
    const res = await apiFetch(url.replace('{z}', String(square.z)).replace('{x}', String(square.x)).replace('{y}', String(square.y)))
    if (!res.ok) throw await failureReason(res, 'read the map')
    return { square, body: res.status === 204 ? new Uint8Array() : new Uint8Array(await res.arrayBuffer()) }
  }))
  const plan: CityPlan = planOf(at, tiles)
  const label = found.where ? `${found.name}, ${found.where}` : found.name
  return plan.parts.length < FEW ? { plan: null, label: '', note: CITY_FEW(label) } : { plan, label, note: '' }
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
