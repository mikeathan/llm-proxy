import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import PlacesBoard from '../../../components/places/PlacesBoard.vue'
import type { PlacesResult, PlacesState } from '../../../types/places'

const api = vi.hoisted(() => ({ state: vi.fn(), find: vi.fn(), result: vi.fn(), names: vi.fn(), setHere: vi.fn(), forgetHere: vi.fn(), setStart: vi.fn(), save: vi.fn(), remove: vi.fn() }))
vi.mock('../../../services/places/placesService', () => ({ PlacesService: api }))
const query = vi.hoisted(() => ({ value: {} as Record<string, string> }))
vi.mock('vue-router', () => ({ useRoute: () => ({ get query() { return query.value } }) }))
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), undoable: vi.fn() }))
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))
// The map needs WebGL, which this browser has not; what the board gives it and takes from it is what is tested here.
vi.mock('../../../components/places/PlacesMap.vue', () => ({ default: defineComponent({
  name: 'PlacesMap', props: ['scene'], emits: ['select', 'drop'],
  setup(_p, { expose }) { expose({ middle: () => ({ lat: 9, lon: 9 }) }); return () => h('div') },
}) }))

const state = (over: Partial<PlacesState> = {}): PlacesState => ({ enabled: true, pins: [], kinds: [{ id: 'interesting', label: 'Interesting' }, { id: 'food', label: 'Food' }], max_meters: 5000, max_zoom: 14, start: { id: 0, name: 'Station', lat: 1, lon: 1 }, ...over })
const place = (id: string, name: string, meters = 240) => ({ id, name, type: 'museum', meters, direction: 'north', lat: 1.001, lon: 1 })
const result = (over: Partial<PlacesResult> = {}): PlacesResult => ({ id: 'abcdef12', what: 'Interesting', center: { lat: 1, lon: 1 }, around: 'Station', meters: 1500, places: [place('n1', '<b>Museum</b>'), place('n2', 'Park', 900)], total: 2, ...over })
const board = async () => {
  const w = mount(PlacesBoard, { global: { stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } } } })
  await flushPromises()
  return w
}

describe('PlacesBoard', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    query.value = {}
    api.state.mockResolvedValue(state())
    api.find.mockResolvedValue(result())
  })

  it('lists the same places the map draws, their names as text', async () => {
    const w = await board()
    expect(w.findAll('[data-test="places-list"] li')).toHaveLength(2)
    expect(w.get('[data-test="places-list"]').text()).toContain('<b>Museum</b>')
    expect(w.find('[data-test="places-list"] b').exists()).toBe(false)
    expect(w.get('[data-test="places-found"]').text()).toBe('Interesting: 2 found within 1.5 km')
    expect(w.findComponent({ name: 'PlacesMap' }).props('scene').places).toHaveLength(2)
  })

  it('opens a place in the list when its dot is pressed, and closes it again from the list', async () => {
    const w = await board()
    w.findComponent({ name: 'PlacesMap' }).vm.$emit('select', 'n2#1')
    await flushPromises()
    const row = w.get('[data-key="n2#1"]')
    expect(row.get('button').attributes('aria-expanded')).toBe('true')
    expect(row.get('a').attributes('href')).toBe('https://www.openstreetmap.org/node/2')
    await row.get('button').trigger('click')
    expect(w.findComponent({ name: 'PlacesMap' }).props('scene').selected).toBeNull()
  })

  it('drops a pin from the map or without a pointer, and saves it under a name', async () => {
    api.save.mockResolvedValue({ id: 4, name: 'Bench', lat: 9, lon: 9 })
    const w = await board()
    await w.get('[data-test="pin-middle"]').trigger('click')
    const panel = w.get('[data-test="pin-panel"]')
    expect(panel.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    await panel.get('input').setValue(' Bench ')
    await panel.get('form').trigger('submit')
    await flushPromises()
    expect(api.save).toHaveBeenCalledWith({ lat: 9, lon: 9 }, 'Bench')
    expect(toast.success).toHaveBeenCalledWith('Saved Bench')
    expect(w.find('[data-test="pin-panel"]').exists()).toBe(false)
  })

  it('keeps the pin when saving fails, and says why', async () => {
    api.save.mockRejectedValue(new Error('50 places are kept already'))
    const w = await board()
    w.findComponent({ name: 'PlacesMap' }).vm.$emit('drop', { lat: 2, lon: 2 })
    await flushPromises()
    await w.get('[data-test="pin-panel"] input').setValue('Bench')
    await w.get('[data-test="pin-panel"] form').trigger('submit')
    await flushPromises()
    expect(toast.error).toHaveBeenCalledWith('50 places are kept already')
    expect(w.find('[data-test="pin-panel"]').exists()).toBe(true)
  })

  it('says why the browser gives no location, and leaves the other ways open', async () => {
    api.state.mockResolvedValue(state({ start: undefined }))
    const w = await board()
    await w.get('[data-test="use-location"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="position-problem"]').text()).toMatch(/location/)
    expect(w.text()).toContain('Where should I look?')
    expect(w.find('[role="search"]').exists()).toBe(true)
  })

  it('points at the switch while the module is off', async () => {
    api.state.mockResolvedValue(state({ enabled: false }))
    const w = await board()
    expect(w.text()).toContain('Around me is off')
    expect(w.findComponent({ name: 'PlacesMap' }).exists()).toBe(false)
  })

  it('offers another try when the search fails, and says when nothing is there', async () => {
    api.find.mockRejectedValueOnce(new Error('the map service did not answer')).mockResolvedValueOnce(result({ places: [], total: 0 }))
    const w = await board()
    expect(w.text()).toContain('the map service did not answer')
    await w.findAll('button').find((b) => b.text() === 'Try again')!.trigger('click')
    await flushPromises()
    expect(w.text()).toContain('Nothing found here')
  })

  it('opens the map a chat linked to', async () => {
    query.value = { result: 'abcdef12' }
    api.result.mockResolvedValue(result({ around: 'Eiffel Tower' }))
    const w = await board()
    expect(w.get('[data-test="places-centre"]').text()).toBe('Eiffel Tower')
    expect(api.find).not.toHaveBeenCalled()
  })
})
