import { beforeEach, describe, expect, it, vi } from 'vitest'
import { usePlaces } from '../../../composables/places/usePlaces'
import type { PlacesResult, PlacesState } from '../../../types/places'

const api = vi.hoisted(() => ({ state: vi.fn(), find: vi.fn(), result: vi.fn(), setHere: vi.fn(), forgetHere: vi.fn(), setStart: vi.fn(), save: vi.fn(), remove: vi.fn(), change: vi.fn(), setQuick: vi.fn() }))
vi.mock('../../../services/places/placesService', () => ({ PlacesService: api }))

const state = (over: Partial<PlacesState> = {}): PlacesState => ({ enabled: true, pins: [], kinds: [{ id: 'interesting', label: 'Interesting', group: 'See' }], quick: [{ what: 'interesting', label: 'Interesting' }], needs: [], max_meters: 5000, max_zoom: 14, ...over })
const result = (over: Partial<PlacesResult> = {}): PlacesResult => ({ id: 'abcdef12', what: 'Interesting', kind: 'interesting', center: { lat: 1, lon: 2 }, around: 'Town', meters: 1500, places: [], total: 0, ...over })
const position = (answer: unknown = { ok: true, point: { lat: 5, lon: 6 } }, blocked: unknown = null) => ({ ask: vi.fn().mockResolvedValue(answer), blocked: vi.fn().mockReturnValue(blocked) }) as never
const START = { id: 0, name: 'Station', lat: 3, lon: 4 }

describe('usePlaces', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    api.state.mockResolvedValue(state())
    api.find.mockResolvedValue(result())
  })

  it('looks around the start point by itself, and never asks the browser on its own', async () => {
    api.state.mockResolvedValue(state({ start: START }))
    const pos = position()
    const p = usePlaces(pos)
    await p.load()
    expect(api.find).toHaveBeenCalledWith({ lat: 3, lon: 4, around: 'Station', what: 'interesting', meters: 1500 })
    expect((pos as { ask: ReturnType<typeof vi.fn> }).ask).not.toHaveBeenCalled()
  })

  it('prefers the browser position the server still has', async () => {
    api.state.mockResolvedValue(state({ start: START, here: { lat: 7, lon: 8 } }))
    const p = usePlaces(position())
    await p.load()
    expect(p.centre.value?.from).toBe('here')
  })

  it('with nowhere to start, says up front what blocks the location', async () => {
    const p = usePlaces(position(undefined, 'insecure'))
    await p.load()
    expect(p.problem.value).toBe('insecure')
    expect(api.find).not.toHaveBeenCalled()
  })

  it('does nothing while it is off', async () => {
    api.state.mockResolvedValue(state({ enabled: false, start: START }))
    const p = usePlaces(position())
    await p.load('abcdef12')
    expect(api.find).not.toHaveBeenCalled()
    expect(api.result).not.toHaveBeenCalled()
  })

  it('opens the map of a link, and falls back to the start point when it is gone', async () => {
    api.state.mockResolvedValue(state({ start: START }))
    api.result.mockResolvedValueOnce(result({ meters: 3000, kind: 'food', what: 'Food' }))
    const p = usePlaces(position())
    await p.load('abcdef12')
    expect([p.centre.value?.name, p.meters.value, p.what.value]).toEqual(['Town', 3000, 'food'])
    expect(api.find).not.toHaveBeenCalled()
    api.result.mockRejectedValueOnce(new Error('gone'))
    await p.load('abcdef34')
    expect(p.centre.value?.name).toBe('Station')
    expect(p.error.value).toBe('')
  })

  it('starts a linked map with nothing chosen and no pin of the map before it', async () => {
    api.result.mockResolvedValue(result())
    const p = usePlaces(position(undefined, 'insecure'))
    await p.load()
    p.selected.value = 'n1#0'
    p.pin.value = { lat: 9, lon: 9 }
    await p.load('abcdef12')
    expect([p.selected.value, p.pin.value, p.problem.value]).toEqual([null, null, null])
  })

  it('drops an answer that a newer look overtook', async () => {
    let first!: (r: PlacesResult) => void
    api.find.mockReturnValueOnce(new Promise((r) => { first = r })).mockResolvedValueOnce(result({ id: 'newer123' }))
    const p = usePlaces(position())
    const old = p.lookAround({ name: 'A', lat: 1, lon: 1 })
    await p.lookAround({ name: 'B', lat: 2, lon: 2 })
    first(result({ id: 'older123' }))
    await old
    expect(p.result.value?.id).toBe('newer123')
    expect(p.busy.value).toBe(false)
  })

  it('tells the server where the owner is only after they pressed, and forgets it on request', async () => {
    const p = usePlaces(position())
    await p.load()
    expect(api.setHere).not.toHaveBeenCalled()
    await p.useLocation()
    expect(api.setHere).toHaveBeenCalledWith({ lat: 5, lon: 6 })
    expect(p.centre.value?.from).toBe('here')
    await p.forgetLocation()
    expect(api.forgetHere).toHaveBeenCalled()
    expect(p.centre.value).toBeNull()
    expect(p.result.value).toBeNull()
  })

  it('keeps what is on the page when the location is refused', async () => {
    const p = usePlaces(position({ ok: false, problem: 'denied' }))
    await p.lookAround({ name: 'A', lat: 1, lon: 1 })
    await p.useLocation()
    expect(p.problem.value).toBe('denied')
    expect(p.centre.value?.name).toBe('A')
    expect(p.locating.value).toBe(false)
  })

  it('looks around a dropped pin, and says why a look failed', async () => {
    const p = usePlaces(position())
    p.dropPin({ lat: 9, lon: 9 })
    api.find.mockRejectedValueOnce(new Error('the map service did not answer'))
    await p.lookAroundPin()
    expect(p.pin.value).toBeNull()
    expect(p.centre.value?.from).toBe('pin')
    expect(p.error.value).toBe('the map service did not answer')
  })

  const found = { id: 'n1', name: 'Museum', type: 'museum', meters: 90, direction: 'north', lat: 1.001, lon: 2 }

  it('opens a found place by its key, and knows when it is one of the saved ones', async () => {
    api.state.mockResolvedValue(state({ start: START, pins: [{ id: 7, name: 'My museum', lat: 1, lon: 2, place: 'n1' }] }))
    api.find.mockResolvedValue(result({ places: [found], total: 1 }))
    const p = usePlaces(position())
    await p.load()
    p.openFound('n1#0')
    expect(p.subject.value).toMatchObject({ id: 'n1', name: 'Museum', meters: 90 })
    expect(p.savedSubject.value?.id).toBe(7)
    p.openFound('n9#4')
    expect([p.subject.value, p.selected.value]).toEqual([null, null])
  })

  it('goes straight to a saved place without another search', async () => {
    const p = usePlaces(position())
    p.openSaved({ id: 7, name: 'Bench', lat: 3, lon: 4 })
    expect(p.subject.value).toMatchObject({ name: 'Bench', lat: 3, lon: 4 })
    expect(api.find).not.toHaveBeenCalled()
  })

  it('opens a landmark searched for by name, and only looks around a town', async () => {
    const p = usePlaces(position())
    await p.pickNamed({ name: 'Paris', type: 'city', id: 'r1', lat: 1, lon: 1 })
    expect(p.subject.value).toBeNull()
    await p.pickNamed({ name: 'Eiffel Tower', type: 'sight', id: 'w5', lat: 2, lon: 2 })
    expect(p.subject.value?.id).toBe('w5')
    expect(api.find).toHaveBeenCalledTimes(2)
  })

  it('searches the map in sight, no wider than a search takes', async () => {
    const p = usePlaces(position())
    await p.load()
    await p.lookInSight({ at: { lat: 5, lon: 5 }, meters: 9000 })
    expect(api.find).toHaveBeenLastCalledWith(expect.objectContaining({ lat: 5, lon: 5, meters: 5000 }))
    expect(p.centre.value?.from).toBe('area')
  })

  it('sends filters only when there are some', async () => {
    const p = usePlaces(position())
    await p.lookAround({ name: 'A', lat: 1, lon: 1 })
    expect(api.find.mock.calls[0]![0]).not.toHaveProperty('needs')
    p.setNeeds(['open'])
    p.setCheck(true)
    expect(api.find).toHaveBeenLastCalledWith(expect.objectContaining({ needs: ['open'], check: true }))
  })

  it('adds a quick search to the row and takes it out again, whatever its case', async () => {
    api.setQuick.mockImplementation(async (q: unknown) => q)
    const p = usePlaces(position())
    await p.load()
    await p.toggleQuick({ what: 'Parcelforce', label: 'Parcelforce' })
    expect(p.state.value?.quick.map((q) => q.what)).toEqual(['interesting', 'Parcelforce'])
    await p.toggleQuick({ what: 'parcelforce', label: 'x' })
    expect(p.state.value?.quick.map((q) => q.what)).toEqual(['interesting'])
  })

  it('reads empty words as the first kind', () => {
    const p = usePlaces(position())
    p.setWhat('  bookshop ')
    expect(p.what.value).toBe('bookshop')
    p.setWhat('   ')
    expect(p.what.value).toBe('interesting')
  })
})
