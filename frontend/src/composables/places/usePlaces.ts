import { computed, ref, shallowRef } from 'vue'
import { PlacesService } from '../../services/places/placesService'
import { PLACES_AREA, PLACES_AREA_TYPES, PLACES_FAILED, PLACES_FIRST_KIND, PLACES_FIRST_METERS, PLACES_HERE, PLACES_PIN, PLACES_SAVED_TYPE, PLACES_START } from '../../constants/places'
import { errorMessage } from '../../utils/errors'
import { placeKey, searchReach } from '../../utils/places/geo'
import { useBrowserPosition } from './useBrowserPosition'
import type { GeoPoint, MapSight, NamedPlace, PinWords, PlaceSubject, PlacesCentre, PlacesPin, PlacesQuick, PlacesResult, PlacesState, PositionProblem } from '../../types/places'

export const sameWords = (a: string, b: string): boolean => a.trim().toLowerCase() === b.trim().toLowerCase()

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
  /** The found place that is marked, and the place whose panel is open: a found one, one searched for by name, or a saved one. */
  const selected = ref<string | null>(null)
  const subject = shallowRef<PlaceSubject | null>(null)
  const needs = ref<string[]>([])
  const check = ref(false)
  const pin = shallowRef<GeoPoint | null>(null)
  const problem = ref<PositionProblem | null>(null)
  const locating = ref(false)

  let turn = 0

  function closePlace(): void {
    selected.value = null
    subject.value = null
  }

  async function look(): Promise<void> {
    if (!centre.value) return
    const mine = ++turn
    busy.value = true
    error.value = ''
    closePlace()
    try {
      const found = await PlacesService.find({ ...centre.value.point, around: centre.value.name, what: what.value, meters: meters.value, ...(needs.value.length ? { needs: needs.value } : {}), ...(check.value ? { check: true } : {}) })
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
    closePlace()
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
    if (state.value) state.value = { ...state.value, here: got.point }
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

  const lookAround = (p: GeoPoint & { name: string }): Promise<void> => lookFrom({ point: { lat: p.lat, lon: p.lon }, name: p.name, from: 'place' })

  /** Looks around a place searched for by name; one that is a sight or a shop and no town is opened too. */
  function pickNamed(p: NamedPlace): Promise<void> {
    const looking = lookAround(p)
    if (p.id && p.type && !PLACES_AREA_TYPES.includes(p.type)) subject.value = { id: p.id, name: p.name, type: p.type, lat: p.lat, lon: p.lon }
    return looking
  }

  /** Searches the part of the map that is in sight. */
  function lookInSight(sight: MapSight): Promise<void> {
    meters.value = searchReach(sight.meters, state.value?.max_meters ?? sight.meters)
    return lookFrom({ point: sight.at, name: PLACES_AREA, from: 'area' })
  }

  /** Opens a found place by its key, as the list and the map name it; null closes the panel. */
  function openFound(key: string | null): void {
    const found = key === null ? undefined : result.value?.places.find((p, i) => placeKey(p, i) === key)
    if (!found) return closePlace()
    pin.value = null
    selected.value = key
    subject.value = { id: found.id, name: found.name || found.type, type: found.type, lat: found.lat, lon: found.lon, meters: found.meters }
  }

  function openSaved(p: PlacesPin): void {
    pin.value = null
    selected.value = null
    subject.value = { id: p.place, name: p.name, type: PLACES_SAVED_TYPE, lat: p.lat, lon: p.lon }
  }
  const lookAroundPin = (): Promise<void> => (pin.value ? lookFrom({ point: pin.value, name: PLACES_PIN, from: 'pin' }) : Promise.resolve())

  function setWhat(next: string): void {
    what.value = next.trim() || PLACES_FIRST_KIND
    void look()
  }

  function setNeeds(next: string[]): void {
    needs.value = next
    void look()
  }

  function setCheck(on: boolean): void {
    check.value = on
    void look()
  }

  function setMeters(next: number): void {
    meters.value = next
    void look()
  }

  function dropPin(at: GeoPoint | null): void {
    pin.value = at
    if (at) closePlace()
  }

  async function savePlace(at: GeoPoint, name: string, more: Partial<Omit<PlacesPin, 'id'>> = {}): Promise<PlacesPin> {
    const saved = await PlacesService.save(at, name, more)
    await refresh()
    return saved
  }

  async function changePlace(id: number, words: PinWords): Promise<void> {
    await PlacesService.change(id, words)
    await refresh()
  }

  /** Adds a quick search to the row, or takes it out. */
  async function toggleQuick(q: PlacesQuick): Promise<void> {
    if (!state.value) return
    const row = state.value.quick
    const kept = row.filter((r) => !sameWords(r.what, q.what))
    state.value = { ...state.value, quick: await PlacesService.setQuick(kept.length < row.length ? kept : [...row, q]) }
  }

  async function resetQuick(): Promise<void> {
    if (state.value) state.value = { ...state.value, quick: await PlacesService.setQuick([]) }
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
  /** The saved place the open panel is about, whether it was opened from the saved list or found again in a search. */
  const savedSubject = computed(() => {
    const s = subject.value
    return s ? saved.value.find((p) => (s.id ? p.place === s.id : p.lat === s.lat && p.lon === s.lon)) ?? null : null
  })
  const enabled = computed(() => state.value?.enabled === true)

  return {
    state, loading, loadError, enabled, saved, kinds, centre, what, meters, needs, check, result, busy, error, selected, subject, savedSubject, pin, problem, locating,
    load, look, useLocation, forgetLocation, lookAround, lookAroundPin, lookInSight, pickNamed, openFound, openSaved, closePlace, setWhat, setMeters, setNeeds, setCheck, dropPin,
    savePlace, changePlace, removePlace, makeStart, toggleQuick, resetQuick,
  }
}
