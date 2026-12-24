import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { useDirections } from '../../../composables/places/useDirections'
import type { Directions, PositionAnswer } from '../../../types/places'

const api = vi.hoisted(() => ({ directions: vi.fn() }))
vi.mock('../../../services/places/placesService', () => ({ PlacesService: api }))

const HOME = { name: 'Station', lat: 48.85, lon: 2.29 }
const PARK = { name: 'Park', lat: 48.86, lon: 2.3 }
const route = (over: Partial<Directions> = {}): Directions => ({ by: 'walk', meters: 1200, seconds: 900, line: [[2.29, 48.85], [2.3, 48.86]], steps: [], ...over })
const ask = vi.fn<() => Promise<PositionAnswer>>()
const make = () => useDirections({ ask, blocked: () => null })

describe('useDirections', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    localStorage.clear()
    api.directions.mockResolvedValue(route())
  })

  it('asks for the way once both ends are known, and only when it is opened', async () => {
    const d = make()
    expect(api.directions).not.toHaveBeenCalled()
    d.open(PARK, HOME)
    await flushPromises()
    expect(api.directions).toHaveBeenCalledWith({ from: { lat: 48.85, lon: 2.29 }, to: { lat: 48.86, lon: 2.3 }, by: 'walk' })
    expect(d.trip.value).toEqual({ from: HOME, to: PARK, line: route().line })
  })

  it('without a start asks for one, and takes it from the map', async () => {
    const d = make()
    d.open(PARK, null)
    expect(d.editing.value).toBe('from')
    expect(api.directions).not.toHaveBeenCalled()
    d.press(HOME)
    await flushPromises()
    expect(d.from.value).toEqual(HOME)
    expect(d.editing.value).toBeNull()
    expect(api.directions).toHaveBeenCalledTimes(1)
    d.press({ name: 'Elsewhere', lat: 1, lon: 1 })
    expect(d.from.value, 'a press on the map with nothing to fill changes nothing').toEqual(HOME)
  })

  it('does not start at the place it goes to', () => {
    const d = make()
    d.open(PARK, { ...PARK, name: 'Your start point' })
    expect(d.from.value).toBeNull()
  })

  it('swaps the ends and remembers the way of travelling, asking once for each', async () => {
    const d = make()
    d.open(PARK, HOME)
    await flushPromises()
    api.directions.mockResolvedValue(route({ by: 'cycle', seconds: 300 }))
    d.setBy('cycle')
    await flushPromises()
    expect(d.route.value?.seconds).toBe(300)
    d.setBy('walk')
    await flushPromises()
    expect(d.route.value?.seconds).toBe(900)
    expect(api.directions).toHaveBeenCalledTimes(2)
    d.swap()
    await flushPromises()
    expect(api.directions).toHaveBeenLastCalledWith({ from: { lat: 48.86, lon: 2.3 }, to: { lat: 48.85, lon: 2.29 }, by: 'walk' })
    d.setBy('drive')
    await flushPromises()
    expect(make().by.value).toBe('drive')
  })

  it('asks once for each way of travelling, also when it is switched before the answer', async () => {
    const d = make()
    let answer!: (d: Directions) => void
    api.directions.mockReturnValueOnce(new Promise<Directions>((done) => { answer = done }))
    d.open(PARK, HOME)
    d.setBy('cycle')
    d.setBy('walk')
    expect(d.busy.value).toBe(true)
    answer(route({ seconds: 77 }))
    await flushPromises()
    expect(d.route.value?.seconds).toBe(77)
    expect(d.busy.value).toBe(false)
    expect(api.directions).toHaveBeenCalledTimes(2)
  })

  it('drops an answer that a newer question or closing overtook', async () => {
    let first!: (v: Directions) => void
    api.directions.mockReturnValueOnce(new Promise((r) => { first = r }))
    const d = make()
    d.open(PARK, HOME)
    d.setBy('drive')
    await flushPromises()
    first(route({ seconds: 1 }))
    await flushPromises()
    expect(d.route.value?.seconds).toBe(900)
    d.close()
    expect([d.active.value, d.trip.value, d.route.value, d.from.value]).toEqual([false, null, null, null])
  })

  it('says why there is no route, and tries again', async () => {
    api.directions.mockRejectedValueOnce(new Error('too far to walk'))
    const d = make()
    d.open(PARK, HOME)
    await flushPromises()
    expect(d.error.value).toContain('too far to walk')
    expect(d.trip.value?.line).toEqual([])
    await d.read()
    expect(d.error.value).toBe('')
  })

  it('starts from the browser location only when that is pressed', async () => {
    const d = make()
    d.open(PARK, null)
    expect(ask).not.toHaveBeenCalled()
    ask.mockResolvedValueOnce({ ok: false, problem: 'insecure' })
    await d.locate('from')
    expect(d.problem.value).toBe('insecure')
    ask.mockResolvedValueOnce({ ok: true, point: { lat: 1, lon: 2 } })
    await d.locate('from')
    expect(d.from.value).toMatchObject({ lat: 1, lon: 2 })
    expect(d.problem.value).toBeNull()
  })

  it('does not put a late location over an end that was chosen meanwhile', async () => {
    const d = make()
    d.open(PARK, null)
    let give!: (a: PositionAnswer) => void
    ask.mockReturnValueOnce(new Promise((r) => { give = r }))
    const asking = d.locate('from')
    d.setEnd('from', HOME)
    expect(d.locating.value).toBe(false)
    give({ ok: true, point: { lat: 1, lon: 2 } })
    await asking
    await flushPromises()
    expect(d.from.value).toEqual(HOME)
    expect(api.directions).toHaveBeenCalledTimes(1)
  })

  it('does not take a location that came after it was closed', async () => {
    const d = make()
    d.open(PARK, null)
    let give!: (a: PositionAnswer) => void
    ask.mockReturnValueOnce(new Promise((r) => { give = r }))
    const asking = d.locate('from')
    d.close()
    give({ ok: true, point: { lat: 1, lon: 2 } })
    await asking
    expect(d.from.value).toBeNull()
    expect(api.directions).not.toHaveBeenCalled()
  })
})
