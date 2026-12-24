import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PlaceSearch from '../../../components/places/PlaceSearch.vue'
import PlacesSetup from '../../../components/places/PlacesSetup.vue'
import PlacesStorage from '../../../components/places/PlacesStorage.vue'
import PlacesMapCard from '../../../components/AgentIde/assistant/PlacesMapCard.vue'
import type { PlacesResult } from '../../../types/places'

const api = vi.hoisted(() => ({ state: vi.fn(), result: vi.fn(), names: vi.fn(), setStart: vi.fn(), clearStart: vi.fn(), storage: vi.fn(), guess: vi.fn(), saveArea: vi.fn(), updateArea: vi.fn(), removeArea: vi.fn(), setLimit: vi.fn(), clearCache: vi.fn() }))
vi.mock('../../../services/places/placesService', () => ({ PlacesService: api }))
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))
vi.mock('../../../components/places/PlacesMap.vue', () => ({ default: { name: 'PlacesMap', props: { scene: Object, cooperative: Boolean }, emits: ['select'], template: '<div />' } }))
const confirm = vi.hoisted(() => vi.fn())
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
const stubs = { RouterLink: { props: ['to'], template: '<a :data-to="JSON.stringify(to)"><slot /></a>' } }
const PARIS = { name: 'Paris', where: 'France', lat: 48.85, lon: 2.35 }

const EMPTY = { cache_bytes: 0, limit_mb: 500, area_bytes: 0, area_limit: 2147483648, areas: [] }
beforeEach(() => {
  vi.resetAllMocks()
  api.storage.mockResolvedValue(EMPTY)
})

describe('PlaceSearch', () => {
  const near = { lat: 1, lon: 2 }
  it('sends the words when asked and never while they are typed', async () => {
    api.names.mockResolvedValue([PARIS, { ...PARIS, where: 'Texas, United States' }])
    const w = mount(PlaceSearch, { props: { near } })
    await w.get('input').setValue('Paris')
    await flushPromises()
    expect(api.names).not.toHaveBeenCalled()
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(api.names).toHaveBeenCalledWith('Paris', near)
    const rows = w.findAll('[data-test="place-names"] button')
    expect(rows.map((r) => r.text())).toEqual(['ParisFrance', 'ParisTexas, United States'])
    await rows[0]!.trigger('click')
    expect(w.emitted('pick')).toEqual([[PARIS]])
    expect(w.find('[data-test="place-names"]').exists()).toBe(false)
  })

  it('drops an answer to words that were changed since', async () => {
    let answer!: (v: unknown) => void
    api.names.mockReturnValue(new Promise((r) => { answer = r }))
    const w = mount(PlaceSearch, { props: { near: null } })
    await w.get('input').setValue('Paris')
    await w.get('form').trigger('submit')
    await w.get('input').setValue('Rome')
    answer([PARIS])
    await flushPromises()
    expect(w.find('[data-test="place-names"]').exists()).toBe(false)
  })

  it('says when no place has the name, and when the search failed', async () => {
    api.names.mockResolvedValueOnce([]).mockRejectedValueOnce(new Error('busy'))
    const w = mount(PlaceSearch, { props: { near: null } })
    await w.get('input').setValue('Xyzzy')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(w.text()).toContain('No place with that name')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(w.text()).toContain('busy')
  })
})

describe('PlacesSetup', () => {
  it('says who sees what, and saves a searched town as the start point', async () => {
    api.state.mockResolvedValue({ enabled: true, pins: [], kinds: [], quick: [], needs: [], max_meters: 1, max_zoom: 1 })
    api.names.mockResolvedValue([PARIS])
    api.setStart.mockResolvedValue({})
    const w = mount(PlacesSetup, { global: { stubs } })
    await flushPromises()
    for (const who of ['OpenFreeMap', 'Photon', 'Mapterhorn', 'Nominatim', 'Wikipedia', 'Your model']) expect(w.text()).toContain(who)
    await w.get('input').setValue('Paris')
    await w.get('form').trigger('submit')
    await flushPromises()
    await w.get('[data-test="place-names"] button').trigger('click')
    await flushPromises()
    expect(api.setStart).toHaveBeenCalledWith({ lat: 48.85, lon: 2.35 }, 'Paris')
    expect(toast.success).toHaveBeenCalled()
  })
})

describe('PlacesStorage', () => {
  const area = { ...PARIS, id: 3, meters: 5000, layers: ['streets'], state: 'kept', tiles: 9, bytes: 3 * 1024 * 1024 }
  const open = async (storage: object = EMPTY) => {
    api.storage.mockResolvedValue(storage)
    const w = mount(PlacesStorage, { props: { start: PARIS }, global: { stubs } })
    await flushPromises()
    return w
  }

  it('says how large an area is before anything is fetched, then saves it', async () => {
    api.guess.mockResolvedValue({ tiles: 90, bytes: 12 * 1024 * 1024 })
    const w = await open()
    expect(w.get('[data-test="cache-clear"]').attributes('disabled')).toBeDefined()
    await w.get('[data-test="area-add"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="area-form"]').text()).toContain('At most about 12 MB')
    expect(api.saveArea).not.toHaveBeenCalled()
    await w.get('[data-test="area-save"]').trigger('submit')
    await flushPromises()
    expect(api.saveArea).toHaveBeenCalledWith({ name: 'Paris', lat: 48.85, lon: 2.35, meters: 5000, layers: ['streets'] })
  })

  it('says why an area cannot be saved', async () => {
    api.guess.mockRejectedValue(new Error('this area is too large'))
    const w = await open()
    await w.get('[data-test="area-add"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="area-form"]').text()).toContain('this area is too large')
    expect(w.get('[data-test="area-save"]').attributes('disabled')).toBeDefined()
  })

  it('lists an area with its size, updates it, and asks before removing it', async () => {
    const w = await open({ ...EMPTY, areas: [area] })
    const row = w.get('[data-area="3"]')
    expect(row.text()).toContain('Kept, 5.0 km, Streets and places, 3 MB')
    await row.findAll('button')[0]!.trigger('click')
    expect(api.updateArea).toHaveBeenCalledWith(3)
    await flushPromises()
    confirm.mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    await row.findAll('button')[1]!.trigger('click')
    await flushPromises()
    expect(api.removeArea).not.toHaveBeenCalled()
    await row.findAll('button')[1]!.trigger('click')
    await flushPromises()
    expect(api.removeArea).toHaveBeenCalledWith(3)
  })
})

describe('PlacesMapCard', () => {
  const card = { key: 'a|abcdef12', conversationId: 'a', id: 'abcdef12' }
  const kept: PlacesResult = { id: 'abcdef12', what: 'Food', center: { lat: 1, lon: 1 }, around: 'x', meters: 1500, total: 1, places: [{ id: 'n1', name: 'Bistro', type: 'restaurant', meters: 240, direction: 'north', lat: 1, lon: 1 }] }
  const mountCard = async (open: boolean) => {
    const w = mount(PlacesMapCard, { props: { card, open }, global: { stubs } })
    await flushPromises()
    return w
  }

  it('draws the newest map and names the dot that is pressed', async () => {
    api.result.mockResolvedValue(kept)
    const w = await mountCard(true)
    expect(w.text()).toContain('Food: 1 found within 1.5 km')
    expect(w.findComponent({ name: 'PlacesMap' }).props('cooperative')).toBe(true)
    w.findComponent({ name: 'PlacesMap' }).vm.$emit('select', 'n1#0')
    await flushPromises()
    expect(w.text()).toMatch(/Bistro,\s*restaurant, 240 m north/)
    expect(w.get('a').attributes('data-to')).toContain('abcdef12')
  })

  it('reads nothing for an older map until it is asked for', async () => {
    api.result.mockResolvedValue(kept)
    const w = await mountCard(false)
    expect(api.result).not.toHaveBeenCalled()
    await w.findAll('button').find((b) => b.text() === 'Show the map')!.trigger('click')
    await flushPromises()
    expect(w.findComponent({ name: 'PlacesMap' }).exists()).toBe(true)
  })

  it('says when the map is no longer kept, with no link to it', async () => {
    api.result.mockRejectedValue(new Error('404'))
    const w = await mountCard(true)
    expect(w.get('[data-test="places-card-gone"]').text()).toContain('no longer kept')
    expect(w.find('a').exists()).toBe(false)
    await w.get('[data-test="places-card-dismiss"]').trigger('click')
    expect(w.emitted('dismiss')).toHaveLength(1)
  })
})
