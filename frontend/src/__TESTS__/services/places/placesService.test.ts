import { beforeEach, describe, expect, it, vi } from 'vitest'
import { PlacesService, placePhotoUrl, placesTileUrl } from '../../../services/places/placesService'

const apiFetch = vi.hoisted(() => vi.fn())
vi.mock('../../../services/httpClient', () => ({ apiFetch }))
const answers = (body: unknown, status = 200) => apiFetch.mockImplementation(async () => new Response(status === 204 ? null : JSON.stringify(body), { status }))

describe('PlacesService', () => {
  beforeEach(() => apiFetch.mockReset())

  it('never puts a position in an address', async () => {
    answers({ places: [] })
    const at = { lat: 48.8584, lon: 2.2945 }
    await PlacesService.find({ ...at, what: 'food', around: 'x', meters: 500 })
    await PlacesService.names('Paris', at)
    await PlacesService.setStart(at, 'x')
    await PlacesService.save(at, 'x')
    await PlacesService.directions({ from: at, to: { lat: 1, lon: 1 }, by: 'walk' })
    await PlacesService.guess({ ...at, name: 'x', meters: 2000, layers: ['streets'] })
    await PlacesService.saveArea({ ...at, name: 'x', meters: 2000, layers: ['streets'] })
    answers(null, 204)
    await PlacesService.setHere(at)
    for (const [url, init] of apiFetch.mock.calls) {
      expect(url).not.toMatch(/48|2\.29/)
      expect(String(init.body)).toContain('48.8584')
    }
  })

  it('takes only a plain "there is none" for a missing picture', async () => {
    const tile = { z: 14, x: 8125, y: 5308 }
    for (const [status, there] of [[200, true], [404, false], [503, true]] as const) {
      answers({}, status)
      expect(await PlacesService.hasPicture(tile)).toBe(there)
    }
    expect(apiFetch).toHaveBeenCalledWith('/admin/api/places/tiles/satellite/14/8125/5308')
  })

  it('reads no names as an empty list, and leaves the position out when there is none', async () => {
    answers({ places: null })
    expect(await PlacesService.names('x', null)).toEqual([])
    expect(JSON.parse(apiFetch.mock.calls[0]![1].body)).toEqual({ text: 'x' })
  })

  it('gives the reason the server gave, and keeps an id inside its own path', async () => {
    answers({ error: 'no such map' }, 404)
    await expect(PlacesService.result('../pins')).rejects.toThrow(/no such map/)
    expect(apiFetch.mock.calls[0]![0]).toBe('/admin/api/places/results/..%2Fpins')
  })

  it('reads tiles from this server', () => {
    expect(placesTileUrl('http://here', 'terrain')).toBe('http://here/admin/api/places/tiles/terrain/{z}/{x}/{y}')
    expect(placePhotoUrl('../x')).toBe('/admin/api/places/photos/..%2Fx')
  })
})
