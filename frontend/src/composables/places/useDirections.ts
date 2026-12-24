import { computed, ref, shallowRef } from 'vue'
import { PlacesService } from '../../services/places/placesService'
import { PLACES_FAILED, PLACES_HERE, TRAVEL_WAYS } from '../../constants/places'
import { errorMessage } from '../../utils/errors'
import { metersBetween } from '../../utils/places/geo'
import { usePersistedState } from '../ui/usePersistedState'
import { useBrowserPosition } from './useBrowserPosition'
import type { Directions, GeoPoint, MapTrip, PositionProblem, RouteEnd, RouteEndId, TravelBy } from '../../types/places'

const SAME_SPOT_METERS = 10
const NO_LINE: MapTrip['line'] = []

const point = ({ lat, lon }: GeoPoint): GeoPoint => ({ lat, lon })
const parseBy = (data: unknown): TravelBy | null => TRAVEL_WAYS.find((w) => w.value === data)?.value ?? null

/** The route view: a start, a destination, how to travel, and the way between them. Nothing is asked before it is opened, and closing it forgets all but how the owner travels. */
export function useDirections(position: Pick<ReturnType<typeof useBrowserPosition>, 'ask' | 'blocked'> = useBrowserPosition()) {
  const active = ref(false)
  const from = shallowRef<RouteEnd | null>(null)
  const to = shallowRef<RouteEnd | null>(null)
  const by = usePersistedState<TravelBy>('places-travel-by', { version: 1, fallback: 'walk', parse: parseBy })
  /** The end that is being chosen; a press on the map fills it. */
  const editing = ref<RouteEndId | null>(null)
  const route = shallowRef<Directions | null>(null)
  const busy = ref(false)
  const error = ref('')
  const problem = ref<PositionProblem | null>(null)
  const locating = ref(false)

  /** The answers for these two ends, so going back to a way of travelling asks nobody again. */
  const known = new Map<TravelBy, Directions>()
  /** The questions for these two ends, so switching to and fro before an answer asks once too. */
  const asking = new Map<TravelBy, Promise<Directions>>()
  let turn = 0
  /** Goes up whenever an end changes, so a location that comes late finds that nobody waits for it. */
  let chosen = 0

  function ask(start: RouteEnd, end: RouteEnd, way: TravelBy): Promise<Directions> {
    const asked = asking.get(way) ?? PlacesService.directions({ from: point(start), to: point(end), by: way })
    asking.set(way, asked)
    return asked
  }

  async function read(): Promise<void> {
    const mine = ++turn
    const way = by.value
    error.value = ''
    route.value = known.get(way) ?? null
    busy.value = false
    if (route.value || !from.value || !to.value) return
    busy.value = true
    const ends = chosen
    try {
      const got = await ask(from.value, to.value, way)
      if (ends === chosen) known.set(way, got)
      if (mine === turn) route.value = got
    } catch (err) {
      if (ends === chosen) asking.delete(way) // so that it can be tried again
      if (mine === turn) error.value = errorMessage(err, PLACES_FAILED)
    } finally {
      if (mine === turn) busy.value = false
    }
  }

  function setEnds(start: RouteEnd | null, end: RouteEnd | null): void {
    from.value = start
    to.value = end
    known.clear()
    asking.clear()
    chosen++
    locating.value = false
    problem.value = null
    editing.value = !start ? 'from' : !end ? 'to' : null
    void read()
  }

  /** Opens the way to a place, or to one that is still to be chosen, from a start that is known already, if there is one. */
  function open(destination: RouteEnd | null, start: RouteEnd | null): void {
    active.value = true
    setEnds(start && destination && metersBetween(start, destination) < SAME_SPOT_METERS ? null : start, destination)
  }

  function close(): void {
    active.value = false
    setEnds(null, null)
    editing.value = null
  }

  const setEnd = (which: RouteEndId, end: RouteEnd): void => (which === 'from' ? setEnds(end, to.value) : setEnds(from.value, end))
  const swap = (): void => setEnds(to.value, from.value)

  function setBy(next: TravelBy): void {
    by.value = next
    void read()
  }

  /** A place on the map was pressed: it fills the end that is being chosen, or nothing. */
  function press(at: RouteEnd): void {
    if (editing.value) setEnd(editing.value, at)
  }

  /** Puts the browser's position at one end. It is used for this route only: neither the look around nor the assistant is told. */
  async function locate(which: RouteEndId): Promise<void> {
    const mine = ++chosen
    problem.value = null
    locating.value = true
    const got = await position.ask()
    if (mine !== chosen) return // closed, or an end was chosen meanwhile
    locating.value = false
    if (got.ok) setEnd(which, { name: PLACES_HERE, ...got.point })
    else problem.value = got.problem
  }

  /** What the map draws of it; null while it is closed. */
  const trip = computed<MapTrip | null>(() => (active.value ? { from: from.value, to: to.value, line: route.value?.line ?? NO_LINE } : null))

  return { active, from, to, by, editing, route, busy, error, problem, locating, trip, open, close, setEnd, swap, setBy, press, locate, read }
}
