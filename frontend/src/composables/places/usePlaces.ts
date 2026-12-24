import { computed, ref, shallowRef } from 'vue'
import { PlacesService } from '../../services/places/placesService'
import { PLACES_FAILED, PLACES_FIRST_KIND, PLACES_FIRST_METERS, PLACES_HERE, PLACES_PIN, PLACES_START } from '../../constants/places'
import { errorMessage } from '../../utils/errors'
import { useBrowserPosition } from './useBrowserPosition'
import type { GeoPoint, NamedPlace, PlacesCentre, PlacesPin, PlacesResult, PlacesState, PositionProblem } from '../../types/places'

/** The Around me board: where to look, what for, and what was found. One look runs at a time; an answer that a newer look overtook is dropped. */
export function usePlaces(position = useBrowserPosition()) {
  const state = ref<PlacesState | null>(null)
  const loading = ref(true)
  const loadError = ref('')

  const centre = shallowRef<PlacesCentre | null>(null)
  const what = ref(PLACES_FIRST_KIND)
  const meters = ref(PLACES_FIRST_METERS)
  const result = shallowRef<PlacesResult | null>(null)
  const busy = ref(false)
  const error = ref('')
  const selected = ref<string | null>(null)
  const pin = shallowRef<GeoPoint | null>(null)
  const problem = ref<PositionProblem | null>(null)
  const locating = ref(false)

  let turn = 0

  async function look(): Promise<void> {
    if (!centre.value) return
    const mine = ++turn
    busy.value = true
    error.value = ''
    selected.value = null
    try {
      const found = await PlacesService.find({ ...centre.value.point, around: centre.value.name, what: what.value, meters: meters.value })
      if (mine === turn) result.value = found
    } catch (err) {
      if (mine !== turn) return
      result.value = null
      error.value = errorMessage(err, PLACES_FAILED)
    } finally {
      if (mine === turn) busy.value = false
    }
  }

  function lookFrom(next: PlacesCentre): Promise<void> {
    centre.value = next
    pin.value = null
    problem.value = null
    result.value = null
    return look()
  }

  /** Opens a kept result, as a link from the chat does. */
  async function open(id: string): Promise<boolean> {
    const mine = ++turn
    busy.value = true
    error.value = ''
    selected.value = null
    pin.value = null
    problem.value = null
    try {
      const kept = await PlacesService.result(id)
      if (mine !== turn) return true
      centre.value = { point: kept.center, name: kept.around, from: 'result' }
      meters.value = kept.meters
      what.value = kept.kind || kept.what
      result.value = kept
      return true
    } catch (err) {
      if (mine === turn) error.value = errorMessage(err, PLACES_FAILED)
      return false
    } finally {
      if (mine === turn) busy.value = false
    }
  }

  async function refresh(): Promise<void> {
    state.value = await PlacesService.state()
  }

  /** Reads what is kept, then looks around the first place it knows: the kept result, the browser's position, or the start point. */
  async function load(resultId?: string): Promise<void> {
    loading.value = true
    loadError.value = ''
    try {
      await refresh()
    } catch (err) {
      loadError.value = errorMessage(err, PLACES_FAILED)
      return
    } finally {
      loading.value = false
    }
    const s = state.value
    if (!s?.enabled) return
    if (resultId && (await open(resultId))) return
    if (s.here) await lookFrom({ point: s.here, name: PLACES_HERE, from: 'here' })
    else if (s.start) await lookFrom({ point: { lat: s.start.lat, lon: s.start.lon }, name: s.start.name || PLACES_START, from: 'start' })
    else problem.value = position.blocked()
  }

  async function useLocation(): Promise<void> {
    problem.value = null
    locating.value = true
    const got = await position.ask()
    locating.value = false
    if (!got.ok) {
      problem.value = got.problem
      return
    }
    try {
      await PlacesService.setHere(got.point)
    } catch (err) {
      error.value = errorMessage(err, PLACES_FAILED)
      return
    }
    await lookFrom({ point: got.point, name: PLACES_HERE, from: 'here' })
  }

  /** Forgets the browser's position on the server and on this page. */
  async function forgetLocation(): Promise<void> {
    await PlacesService.forgetHere()
    if (centre.value?.from === 'here') {
      turn++
      busy.value = false
      centre.value = null
      result.value = null
    }
    await refresh()
  }

  const lookAround = (p: NamedPlace | PlacesPin): Promise<void> => lookFrom({ point: { lat: p.lat, lon: p.lon }, name: p.name, from: 'place' })
  const lookAroundPin = (): Promise<void> => (pin.value ? lookFrom({ point: pin.value, name: PLACES_PIN, from: 'pin' }) : Promise.resolve())

  function setWhat(next: string): void {
    what.value = next.trim() || PLACES_FIRST_KIND
    void look()
  }

  function setMeters(next: number): void {
    meters.value = next
    void look()
  }

  function dropPin(at: GeoPoint | null): void {
    pin.value = at
    if (at) selected.value = null
  }

  async function savePlace(at: GeoPoint, name: string): Promise<PlacesPin> {
    const saved = await PlacesService.save(at, name)
    await refresh()
    return saved
  }

  async function removePlace(id: number): Promise<void> {
    await PlacesService.remove(id)
    await refresh()
  }

  async function makeStart(at: GeoPoint, name: string): Promise<void> {
    await PlacesService.setStart(at, name)
    await refresh()
  }

  const saved = computed(() => state.value?.pins ?? [])
  const kinds = computed(() => state.value?.kinds ?? [])
  const enabled = computed(() => state.value?.enabled === true)

  return {
    state, loading, loadError, enabled, saved, kinds, centre, what, meters, result, busy, error, selected, pin, problem, locating,
    load, look, useLocation, forgetLocation, lookAround, lookAroundPin, setWhat, setMeters, dropPin, savePlace, removePlace, makeStart,
  }
}
