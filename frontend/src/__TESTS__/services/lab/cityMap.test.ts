import { afterEach, describe, expect, it, vi } from 'vitest'
import { partsFor } from '../../../services/lab/frameLibrary'
import { loadCity, placeIn } from '../../../services/lab/cityMap'
import { PlacesService } from '../../../services/places/placesService'
import * as http from '../../../services/httpClient'

afterEach(() => vi.restoreAllMocks())

describe('the place an experiment names for its city', () => {
  it.each([
    ["fx.city(stage, { place: 'London' })", 'London'],
    ['fx.city(stage, {\n  size: 150, place: "St. John\'s, Newfoundland" })', "St. John's, Newfoundland"],
    ["const options = { place: `Paris` }\nfx.city(stage, options)", 'Paris'],
    ["const seat = { place: 'left' }\nfx.city(stage, { place: 'Rome' })", 'Rome'],
    ['fx.city(stage, { size: 150 })', ''],
    ["fx.city(stage, { size: 150 })\nconst seat = { place: 'left' }", ''],
    ["const seat = { place: 'left' }\nfx.city(stage)", ''],
    ["const seat = { place: 'left' }", ''],
    ['fx.city(stage, { place: `${where}` })', ''],
    [`fx.city(stage, { place: '${'x'.repeat(81)}' })`, ''],
  ])('%s', (code, place) => expect(placeIn(code)).toBe(place))

  it('brings the part of the library with the city, after the effects it is put among', () => {
    expect(partsFor("const stage = stage3d(a); fx.city(stage, {})")).toEqual(['clock', 'scene', 'effects', 'land', 'city'])
    expect(partsFor('fx.sky(stage); const city = 1')).toEqual(['clock', 'scene', 'effects'])
  })
})

describe('the map of a place', () => {
  it('is not looked up for an experiment that names none', async () => {
    const names = vi.spyOn(PlacesService, 'names')
    expect(await loadCity('fx.city(stage)')).toBeNull()
    expect(names).not.toHaveBeenCalled()
  })

  it('is looked up by its name alone, and says why a city is an invented one', async () => {
    const names = vi.spyOn(PlacesService, 'names').mockResolvedValue([])
    expect(await loadCity("fx.city(stage, { place: 'Atlantis' })")).toEqual({ plan: null, label: '', note: 'The map knows no place called Atlantis, so the city here is an invented one.' })
    expect(names).toHaveBeenCalledWith('Atlantis', null)
    names.mockRejectedValue(new Error('Around me is switched off: switch it on under Stacks, Places'))
    expect((await loadCity("fx.city(stage, { place: 'Oslo' })"))!.note).toContain('switch it on under Stacks, Places')
  })

  it('is not waited for without end', async () => {
    vi.useFakeTimers()
    vi.spyOn(PlacesService, 'names').mockReturnValue(new Promise(() => {}))
    const found = loadCity("fx.city(stage, { place: 'Slowtown' })")
    await vi.advanceTimersByTimeAsync(26_000)
    expect((await found)!.note).toContain('it took too long')
    vi.useRealTimers()
  })

  it('is no failure of the experiment when a tile is missing, broken or empty', async () => {
    vi.spyOn(PlacesService, 'names').mockResolvedValue([{ name: 'Oslo', where: 'Norway', lat: 59.9, lon: 10.7 }])
    const fetch = vi.spyOn(http, 'apiFetch').mockResolvedValue(new Response(null, { status: 204 }))
    expect((await loadCity("fx.city(stage, { place: 'Oslo 1' })"))!.note).toBe('The map has hardly any buildings for Oslo, Norway, so the city here is an invented one.')
    fetch.mockImplementation(async () => new Response(new Uint8Array([255, 255, 1, 2, 3])))
    expect((await loadCity("fx.city(stage, { place: 'Oslo 2' })"))!.plan).toBeNull()
    fetch.mockImplementation(async () => new Response('{"error":"the map is slow"}', { status: 504 }))
    expect((await loadCity("fx.city(stage, { place: 'Oslo 3' })"))!.note).toContain('the map is slow')
  })
})
