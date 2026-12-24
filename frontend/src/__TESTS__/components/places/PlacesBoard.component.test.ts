import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import PlacesBoard from '../../../components/places/PlacesBoard.vue'
import { fakeMatchMedia } from '../../helpers/fakeMatchMedia'
import { useAskPanel } from '../../../composables/ui/useAskPanel'
import type { PlacesResult, PlacesState } from '../../../types/places'

const api = vi.hoisted(() => ({ state: vi.fn(), find: vi.fn(), result: vi.fn(), names: vi.fn(), setHere: vi.fn(), forgetHere: vi.fn(), setStart: vi.fn(), save: vi.fn(), remove: vi.fn(), change: vi.fn(), details: vi.fn(), directions: vi.fn(), setQuick: vi.fn() }))
vi.mock('../../../services/places/placesService', () => ({ PlacesService: api, placePhotoUrl: (id: string) => `/photos/${id}` }))
const query = vi.hoisted(() => ({ value: {} as Record<string, string> }))
const goTo = vi.hoisted(() => vi.fn())
vi.mock('vue-router', () => ({ useRoute: () => ({ get query() { return query.value } }) }))
const mapStatus = ref('ready')
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), undoable: vi.fn() }))
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))
// The map needs WebGL, which this browser has not; what the board gives it and takes from it is what is tested here.
vi.mock('../../../components/places/PlacesMap.vue', () => ({ default: defineComponent({
  name: 'PlacesMap', props: ['scene', 'look', 'offer', 'cover'], emits: ['select', 'drop', 'saved', 'sight', 'search', 'update:look'],
  setup(_p, { expose }) { expose({ middle: () => ({ lat: 9, lon: 9 }), goTo, status: mapStatus }); return () => h('div') },
}) }))

const state = (over: Partial<PlacesState> = {}): PlacesState => ({ enabled: true, pins: [], kinds: [{ id: 'interesting', label: 'Interesting', group: 'See and do' }, { id: 'food', label: 'Food', group: 'Food and drink' }, { id: 'tyres', label: 'Tyres', group: 'Car' }], quick: [{ what: 'interesting', label: 'Interesting' }, { what: 'food', label: 'Food' }], needs: [{ id: 'open', label: 'Open now' }, { id: 'wheelchair', label: 'Wheelchair access' }], max_meters: 5000, max_zoom: 14, start: { id: 0, name: 'Station', lat: 1, lon: 1 }, ...over })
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
    api.details.mockResolvedValue({ id: 'n2', name: 'Park', type: 'park', lat: 1, lon: 1 })
  })

  it('covers nothing of the map on a wide screen', async () => {
    const w = await board()
    expect(map(w).props('cover')).toBe(0)
    expect(w.find('[data-test="places-tall"]').exists()).toBe(false)
  })

  it('lists the same places the map draws, their names as text', async () => {
    const w = await board()
    expect(w.findAll('[data-test="places-list"] li')).toHaveLength(2)
    expect(w.get('[data-test="places-list"]').text()).toContain('<b>Museum</b>')
    expect(w.find('[data-test="places-list"] b').exists()).toBe(false)
    expect(w.get('[data-test="places-found"]').text()).toBe('Interesting: 2 found within 1.5 km')
    expect(w.findComponent({ name: 'PlacesMap' }).props('scene').places).toHaveLength(2)
  })

  const map = (w: Awaited<ReturnType<typeof board>>) => w.findComponent({ name: 'PlacesMap' })

  it('opens a place when its dot is pressed, in the space of the list, and goes back to the same row', async () => {
    api.details.mockResolvedValue({ id: 'n2', name: 'Park', type: 'park', lat: 1, lon: 1, website: 'https://park.example/', hours: 'Mo-Fr 09:00-17:00; PH off', now: { open: false, until: '09:00' }, about: { text: '<i>Old</i> park.', page: 'https://en.wikipedia.org/wiki/Park' } })
    const w = await board()
    map(w).vm.$emit('select', 'n2#1')
    await flushPromises()
    const panel = w.get('[data-test="place-details"]')
    expect(api.details).toHaveBeenCalledWith('n2')
    expect(w.find('[data-test="places-list"]').exists()).toBe(false)
    expect(panel.text()).toContain('<i>Old</i> park.')
    expect(panel.text()).toContain('Mon-Fri 09:00-17:00')
    expect(panel.get('[data-test="place-now"]').text()).toBe('Closed, opens 09:00')
    expect(panel.get('[data-test="place-website"]').attributes('href')).toBe('https://park.example/')
    expect(map(w).props('scene').selected).toBe('n2#1')
    await panel.get('[data-test="place-back"]').trigger('click')
    expect(map(w).props('scene').selected).toBeNull()
    expect(w.get('[data-key="n2#1"]').classes()).toContain('bg-surface-active')
  })

  it('saves an open place with its entry, and edits what is written about it', async () => {
    api.save.mockResolvedValue({ id: 4, name: 'Park', lat: 1.001, lon: 1, place: 'n2' })
    const w = await board()
    await w.get('[data-key="n2#1"] button').trigger('click')
    await flushPromises()
    api.state.mockResolvedValue(state({ pins: [{ id: 4, name: 'Park', lat: 1.001, lon: 1, place: 'n2' }] }))
    await w.get('[data-test="place-save"]').trigger('click')
    await flushPromises()
    expect(api.save).toHaveBeenCalledWith({ lat: 1.001, lon: 1 }, 'Park', { place: 'n2' })
    await w.get('[data-test="place-edit"]').trigger('click')
    await w.get('[data-test="place-words"] textarea').setValue('Good for a picnic')
    await w.get('[data-test="place-words"]').trigger('submit')
    await flushPromises()
    expect(api.change).toHaveBeenCalledWith(4, { name: 'Park', note: 'Good for a picnic', group: '', favourite: false })
  })

  it('puts a question about the open place in the assistant, for the owner to send', async () => {
    const w = await board()
    await w.get('[data-key="n2#1"] button').trigger('click')
    await flushPromises()
    await w.get('[data-test="place-ask"]').trigger('click')
    expect(useAskPanel().pending.value).toContain('Find out more about Park (park)')
    expect(useAskPanel().open.value).toBe(true)
  })

  it('keeps the rest of the panel when nothing could be read, and offers another try', async () => {
    api.details.mockRejectedValueOnce(new Error('busy'))
    const w = await board()
    await w.get('[data-key="n2#1"] button').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="place-details"]').text()).toContain('busy')
    expect(w.find('[data-test="place-directions"]').exists()).toBe(true)
  })

  it('searches any category from More, and keeps one in the row', async () => {
    api.setQuick.mockResolvedValue([{ what: 'food', label: 'Food' }, { what: 'tyres', label: 'Tyres' }])
    const w = await board()
    await w.get('[data-test="kinds-more"]').trigger('click')
    await w.get('[data-kind="tyres"] button[aria-pressed]').trigger('click')
    await flushPromises()
    expect(api.setQuick).toHaveBeenCalledWith([{ what: 'interesting', label: 'Interesting' }, { what: 'food', label: 'Food' }, { what: 'tyres', label: 'Tyres' }])
    await w.get('[data-kind="tyres"] button').trigger('click')
    expect(api.find).toHaveBeenLastCalledWith(expect.objectContaining({ what: 'tyres' }))
    expect(w.find('#places-kinds').exists()).toBe(false)
  })

  it('keeps words of the owner as a category of their own', async () => {
    api.setQuick.mockResolvedValue([])
    const w = await board()
    await w.get('[data-test="kinds-more"]').trigger('click')
    await w.get('#places-kinds input').setValue('Parcelforce')
    await w.findAll('[data-test="kinds-own"] button')[1]!.trigger('click')
    expect(api.setQuick).toHaveBeenCalledWith(expect.arrayContaining([{ what: 'Parcelforce', label: 'Parcelforce' }]))
  })

  it('shows in the row what was searched last, even when the row does not hold it', async () => {
    const w = await board()
    await w.get('[data-test="kinds-more"]').trigger('click')
    await w.get('[data-kind="tyres"] button').trigger('click')
    expect(w.get('[data-test="quick-row"] [aria-checked="true"]').text()).toBe('Tyres')
  })

  it('counts the filters that are on, and clears them', async () => {
    const w = await board()
    await w.get('[data-test="places-filters"]').trigger('click')
    await w.get('#places-filters input[type="checkbox"]').setValue(true)
    expect(api.find).toHaveBeenLastCalledWith(expect.objectContaining({ needs: ['open'] }))
    expect(w.get('[data-test="places-filters"]').text()).toBe('Filters (1)')
    await w.findAll('#places-filters button').find((b) => b.text() === 'Clear filters')!.trigger('click')
    expect(w.get('[data-test="places-filters"]').text()).toBe('Filters')
  })

  it('goes straight to a saved place, and to typed coordinates', async () => {
    api.state.mockResolvedValue(state({ pins: [{ id: 1, name: 'Bench', lat: 5, lon: 6 }, { id: 2, name: 'Home', lat: 7, lon: 8, favourite: true }] }))
    const w = await board()
    const looks = api.find.mock.calls.length
    await w.get('[data-test="places-saved"]').trigger('click')
    expect(w.get('[data-test="saved-list"]').text()).toMatch(/Station.*Favourites.*Home.*Other places.*Bench/s)
    await w.findAll('[data-test="saved-list"] button').find((b) => b.text() === 'Bench')!.trigger('click')
    expect(map(w).props('scene').focus).toEqual({ lat: 5, lon: 6, name: 'Bench' })
    expect(api.find).toHaveBeenCalledTimes(looks)
    await w.get('[data-test="places-saved"]').trigger('click')
    await w.get('[data-test="point-input"]').setValue('north of here')
    await w.get('#places-saved form').trigger('submit')
    expect(w.get('#places-saved [role="alert"]').text()).toContain('latitude and longitude')
    await w.get('[data-test="point-input"]').setValue('51.5, -0.12')
    await w.get('#places-saved form').trigger('submit')
    expect(goTo).toHaveBeenCalledWith({ lat: 51.5, lon: -0.12 })
    expect(w.find('[data-test="pin-panel"]').exists()).toBe(true)
  })

  it('offers to search the map in sight once it was moved away', async () => {
    const w = await board()
    map(w).vm.$emit('sight', { at: { lat: 1, lon: 1 }, meters: 1600 })
    await flushPromises()
    expect(map(w).props('offer')).toBe(false)
    map(w).vm.$emit('sight', { at: { lat: 1.03, lon: 1 }, meters: 1600 })
    await flushPromises()
    expect(map(w).props('offer')).toBe(true)
    map(w).vm.$emit('search')
    expect(api.find).toHaveBeenLastCalledWith(expect.objectContaining({ lat: 1.03, meters: 1600 }))
  })

  it('gives everything back when removing a saved place is undone', async () => {
    const pin = { id: 1, name: 'Park', lat: 1, lon: 1, place: 'n2', note: 'x', favourite: true }
    api.state.mockResolvedValue(state({ pins: [pin] }))
    const w = await board()
    await w.get('[data-key="n2#1"] button').trigger('click')
    await flushPromises()
    await w.get('[data-test="place-remove"]').trigger('click')
    await flushPromises()
    expect(api.remove).toHaveBeenCalledWith(1)
    toast.undoable.mock.calls[0]![1]()
    await flushPromises()
    expect(api.save).toHaveBeenCalledWith({ lat: 1, lon: 1 }, 'Park', { place: 'n2', note: 'x', favourite: true })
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
    expect(api.save).toHaveBeenCalledWith({ lat: 9, lon: 9 }, 'Bench', {})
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

  describe('the way to a place', () => {
    const WAY = { by: 'walk', meters: 1240, seconds: 4800, line: [[1, 1], [1, 1.001]], steps: [{ text: 'Turn left onto <b>High Street</b>', meters: 90, at: { lat: 1.0005, lon: 1 } }, { text: 'Arrive', meters: 0, at: { lat: 1.001, lon: 1 } }] }
    const openWay = async () => {
      const w = await board()
      await w.get('[data-key="n2#1"] button').trigger('click')
      await flushPromises()
      await w.get('[data-test="place-directions"]').trigger('click')
      await flushPromises()
      return w
    }
    beforeEach(() => {
      localStorage.clear()
      api.directions.mockResolvedValue(WAY)
    })

    it('is one button on the board until it is asked for', async () => {
      const w = await board()
      expect(w.text().match(/directions|route/gi)).toEqual(['Directions']) // the button alone
      expect(map(w).props('scene').trip).toBeNull()
      expect(api.directions).not.toHaveBeenCalled()
    })

    it('opens from a place, in the space of its details, from the start point', async () => {
      const w = await openWay()
      expect(api.directions).toHaveBeenCalledWith({ from: { lat: 1, lon: 1 }, to: { lat: 1.001, lon: 1 }, by: 'walk' })
      expect(w.find('[data-test="place-details"]').exists()).toBe(false)
      const panel = w.get('[data-test="route-panel"]')
      expect(panel.get('[data-test="route-from"]').text()).toContain('Station')
      expect(panel.get('[data-test="route-to"]').text()).toContain('Park')
      expect(panel.get('[data-test="route-found"]').text()).toMatch(/1 h 20 min.*1\.2 km/)
      expect(map(w).props('scene')).toMatchObject({ places: [], focus: null, trip: { line: WAY.line } })
    })

    it('goes from any address to any other, opened from the board', async () => {
      const w = await board()
      const button = w.get('[data-test="places-directions"]')
      await button.trigger('click')
      await flushPromises()
      expect(button.attributes('aria-expanded')).toBe('true')
      expect(w.get('[data-test="route-from"]').text()).toContain('Station')
      expect(api.directions).not.toHaveBeenCalled()
      expect(map(w).props('scene').places).toHaveLength(2)
      api.names.mockResolvedValue([{ name: '1 High Street', lat: 3, lon: 4 }])
      const search = async (end: string) => {
        await w.get(`[data-test="route-${end}"] input`).setValue('1 High Street')
        await w.get(`[data-test="route-${end}"] form`).trigger('submit')
        await flushPromises()
        await w.findAll(`[data-test="route-${end}"] li button`).find((b) => b.text().includes('1 High Street'))!.trigger('click')
        await flushPromises()
      }
      await search('to')
      expect(api.directions).toHaveBeenLastCalledWith({ from: { lat: 1, lon: 1 }, to: { lat: 3, lon: 4 }, by: 'walk' })
      api.names.mockResolvedValue([{ name: '1 High Street', lat: 5, lon: 6 }])
      await w.get('[data-test="route-from"] button').trigger('click')
      await search('from')
      expect(api.directions).toHaveBeenLastCalledWith({ from: { lat: 5, lon: 6 }, to: { lat: 3, lon: 4 }, by: 'walk' })
      await button.trigger('click')
      expect(w.find('[data-test="route-panel"]').exists()).toBe(false)
      expect(w.find('[data-test="places-list"]').exists()).toBe(true)
    })

    it('takes the place that is open as the destination, and never offers the other end', async () => {
      const w = await board()
      await w.get('[data-key="n2#1"] button').trigger('click')
      await flushPromises()
      await w.get('[data-test="places-directions"]').trigger('click')
      await flushPromises()
      expect(api.directions).toHaveBeenLastCalledWith({ from: { lat: 1, lon: 1 }, to: { lat: 1.001, lon: 1 }, by: 'walk' })
      await w.get('[data-test="route-to"] button').trigger('click')
      expect(w.get('[data-test="route-to"]').text()).not.toContain('Station')
      await w.get('[data-test="route-to"] form').trigger('keydown', { key: 'Escape' })
      await w.get('[data-test="route-from"] button').trigger('click')
      expect(w.get('[data-test="route-from"]').text()).toContain('Station')
    })

    it('opens from a pin dropped anywhere, and goes back to it', async () => {
      const w = await board()
      map(w).vm.$emit('drop', { lat: 1.003, lon: 1 })
      await flushPromises()
      await w.get('[data-test="pin-directions"]').trigger('click')
      await flushPromises()
      expect(api.directions).toHaveBeenCalledWith({ from: { lat: 1, lon: 1 }, to: { lat: 1.003, lon: 1 }, by: 'walk' })
      expect(w.get('[data-test="route-to"]').text()).toContain('Dropped pin')
      expect(w.find('[data-test="pin-panel"]').exists()).toBe(false)
      expect(map(w).props('scene').pin).toBeNull() // the end of the route stands there
      await w.get('[data-test="route-close"]').trigger('click')
      await flushPromises()
      expect(w.find('[data-test="pin-panel"]').exists()).toBe(true)
      expect(map(w).props('scene')).toMatchObject({ trip: null, pin: { lat: 1.003, lon: 1 } })
    })

    it('says beside the time that traffic is not known', async () => {
      const w = await openWay()
      await w.findAll('[data-test="route-panel"] [role="radio"]')[2]!.trigger('click')
      await flushPromises()
      expect(api.directions).toHaveBeenLastCalledWith(expect.objectContaining({ by: 'drive' }))
      expect(w.get('[data-test="route-found"]').text()).toContain('Without traffic')
    })

    it('keeps the steps folded until they are asked for, and shows one on the map', async () => {
      const w = await openWay()
      expect(w.find('[data-test="route-steps"]').exists()).toBe(false)
      const toggle = w.get('[data-test="route-steps-toggle"]')
      expect(toggle.text()).toBe('Show 2 steps')
      await toggle.trigger('click')
      expect(toggle.attributes('aria-expanded')).toBe('true')
      const steps = w.get('[data-test="route-steps"]')
      expect(steps.text()).toContain('<b>High Street</b>')
      expect(steps.find('b').exists()).toBe(false)
      await steps.get('button').trigger('click')
      expect(goTo).toHaveBeenCalledWith({ lat: 1.0005, lon: 1 })
    })

    it('goes back to the place and leaves the search as it was', async () => {
      const w = await openWay()
      await w.get('[data-test="route-close"]').trigger('click')
      await flushPromises()
      expect(w.get('[data-test="place-details"]').text()).toContain('Park')
      expect(map(w).props('scene')).toMatchObject({ trip: null, selected: 'n2#1' })
      expect(map(w).props('scene').places).toHaveLength(2)
      expect(api.find).toHaveBeenCalledTimes(1)
    })

    it('with no start known asks for one: typed, saved, or pressed on the map, which drops no pin', async () => {
      api.state.mockResolvedValue(state({ start: undefined, pins: [{ id: 3, name: 'Bench', lat: 1.002, lon: 1 }] }))
      api.names.mockResolvedValue([{ name: 'Paris', where: 'France', lat: 2, lon: 2 }])
      const w = await board()
      map(w).vm.$emit('saved', 3)
      await flushPromises()
      await w.get('[data-test="place-directions"]').trigger('click')
      expect(api.directions).not.toHaveBeenCalled()
      const from = () => w.get('[data-test="route-from"]')
      await from().get('input').setValue('Paris')
      await from().get('form').trigger('submit')
      await flushPromises()
      await from().findAll('li button')[0]!.trigger('click')
      expect(api.directions).toHaveBeenLastCalledWith(expect.objectContaining({ from: { lat: 2, lon: 2 } }))
      await from().get('button').trigger('click')
      map(w).vm.$emit('drop', { lat: 3, lon: 3 })
      await flushPromises()
      expect(api.directions).toHaveBeenLastCalledWith(expect.objectContaining({ from: { lat: 3, lon: 3 } }))
      expect(w.find('[data-test="pin-panel"]').exists()).toBe(false)
      map(w).vm.$emit('drop', { lat: 4, lon: 4 })
      await flushPromises()
      expect(api.directions).toHaveBeenCalledTimes(2)
    })

    it('starts where the browser last said the owner is, also after looking around somewhere else', async () => {
      api.setHere.mockResolvedValue(undefined)
      vi.stubGlobal('isSecureContext', true)
      vi.stubGlobal('navigator', { ...navigator, geolocation: { getCurrentPosition: (ok: (p: unknown) => void) => ok({ coords: { latitude: 5, longitude: 6 } }) } })
      const w = await board()
      await w.get('[data-test="use-location"]').trigger('click')
      await flushPromises()
      await w.get('[data-key="n1#0"] button').trigger('click')
      await flushPromises()
      await w.get('[data-test="place-around"]').trigger('click')
      await flushPromises()
      await w.get('[data-key="n2#1"] button').trigger('click')
      await flushPromises()
      await w.get('[data-test="place-directions"]').trigger('click')
      await flushPromises()
      expect(api.directions).toHaveBeenLastCalledWith(expect.objectContaining({ from: { lat: 5, lon: 6 } }))
      vi.unstubAllGlobals()
    })

    it('gives way to a new search, and says why there is no route', async () => {
      api.directions.mockRejectedValue(new Error('that is too far to walk'))
      const w = await openWay()
      expect(w.get('[data-test="route-panel"]').text()).toContain('that is too far to walk')
      await w.get('[data-test="quick-row"] [aria-checked="false"]').trigger('click')
      await flushPromises()
      expect(w.find('[data-test="route-panel"]').exists()).toBe(false)
      expect(w.find('[data-test="places-list"]').exists()).toBe(true)
    })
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

  describe('on a phone', () => {
    beforeEach(() => { vi.stubGlobal('matchMedia', fakeMatchMedia(390).matchMedia) })
    afterEach(() => {
      vi.unstubAllGlobals()
      mapStatus.value = 'ready'
    })
    type Board = Awaited<ReturnType<typeof board>>
    const hidden = (w: Board) => w.get('[data-test="places-side"]').attributes('style')?.includes('display: none') ?? false
    const press = async (w: Board, at = { lat: 2, lon: 2 }) => {
      map(w).vm.$emit('drop', at)
      await flushPromises()
    }
    const choose = async (w: Board) => {
      map(w).vm.$emit('select', 'n2#1')
      await flushPromises()
    }

    it('leaves the space to the map, with what was found on one line that opens the list', async () => {
      const w = await board()
      const bar = w.get('[data-test="places-results"]')
      expect(bar.get('[role="status"]').text()).toBe('Interesting: 2 found within 1.5 km')
      expect(bar.get('[aria-hidden="true"]').text()).toBe('2 found')
      expect(bar.attributes('aria-expanded')).toBe('false')
      expect(w.findAll('[data-test="places-found"]')).toHaveLength(1)
      expect(hidden(w)).toBe(true)
      await bar.trigger('click')
      expect(bar.attributes('aria-expanded')).toBe('true')
      expect(hidden(w)).toBe(false)
      await bar.trigger('click')
      expect(hidden(w)).toBe(true)
    })

    it('opens a pressed place, and a press on the empty map clears it before one drops a pin', async () => {
      const w = await board()
      await choose(w)
      expect(hidden(w)).toBe(false)
      expect(w.get('[data-test="place-back"]').text()).toBe('Back to the map')
      await press(w)
      expect(w.find('[data-test="place-details"]').exists()).toBe(false)
      expect(map(w).props('scene')).toMatchObject({ selected: null, pin: null })
      expect(hidden(w)).toBe(true)
      await press(w)
      expect(map(w).props('scene').pin).toEqual({ lat: 2, lon: 2 })
      expect(hidden(w)).toBe(false)
      expect(w.get('[data-test="places-side"]').get('[data-test="places-centre"]').element.closest('[style*="display: none"]')).not.toBeNull()
    })

    it('goes back to the list when the place was chosen there, and a press on the map closes both', async () => {
      const w = await board()
      await w.get('[data-test="places-results"]').trigger('click')
      await w.get('[data-key="n2#1"] button').trigger('click')
      await flushPromises()
      expect(w.get('[data-test="place-back"]').text()).toBe('Back to the list')
      await w.get('[data-test="place-back"]').trigger('click')
      expect(hidden(w)).toBe(false)
      expect(w.get('[data-key="n2#1"]').classes()).toContain('bg-surface-active')
      await choose(w)
      await press(w)
      expect(hidden(w)).toBe(true)
    })

    it('opens a place low and lets it grow, and starts low again for the next', async () => {
      const w = await board()
      const side = w.get('[data-test="places-side"]')
      const grow = () => w.get('[data-test="places-tall"]')
      expect(w.find('[data-test="places-tall"]').exists()).toBe(false)
      await choose(w)
      expect(side.classes()).toContain('places-side--folded')
      expect(grow().attributes()).toMatchObject({ 'aria-expanded': 'false', 'aria-label': 'Show more', 'aria-controls': 'places-side' })
      await grow().trigger('click')
      expect(side.classes()).toContain('places-side--tall')
      expect(grow().attributes('aria-label')).toBe('Show less')
      map(w).vm.$emit('select', 'n1#0')
      await flushPromises()
      expect(side.classes()).toContain('places-side--folded')
    })

    it('says how long a route takes first, and shows its ends when it grows or they are being chosen', async () => {
      api.directions.mockResolvedValue({ by: 'walk', meters: 1200, seconds: 900, line: [[1, 1], [1, 1.001]], steps: [] })
      const w = await board()
      await choose(w)
      await w.get('[data-test="place-directions"]').trigger('click')
      await flushPromises()
      const ends = () => w.get('[data-test="route-from"]').element.closest('[style*="display: none"]')
      expect(w.get('[data-test="route-found"]').text()).toContain('15 min')
      expect(ends()).not.toBeNull()
      await w.get('[data-test="places-tall"]').trigger('click')
      expect(ends()).toBeNull()
      await w.get('[data-test="route-from"] button').trigger('click')
      expect(w.find('[data-test="places-tall"]').exists()).toBe(false)
      expect(ends()).toBeNull()
    })

    it('tells the map how much of it is covered: the field and the categories, the field alone, or nothing', async () => {
      api.directions.mockResolvedValue({ by: 'walk', meters: 1200, seconds: 900, line: [[1, 1], [1, 1.001]], steps: [] })
      const w = await board()
      const cover = () => Number(map(w).props('cover'))
      const resting = cover()
      await choose(w)
      expect(cover()).toBeGreaterThan(0)
      expect(cover()).toBeLessThan(resting)
      await w.get('[data-test="place-directions"]').trigger('click')
      await flushPromises()
      expect(cover()).toBe(0)
    })

    it('still pins the middle of the map while the list is open', async () => {
      const w = await board()
      await w.get('[data-test="places-results"]').trigger('click')
      await w.get('[data-test="pin-middle"]').trigger('click')
      expect(map(w).props('scene').pin).toEqual({ lat: 9, lon: 9 })
    })

    it('shows without a press what stands in the way of a search', async () => {
      api.find.mockRejectedValueOnce(new Error('the map service did not answer')).mockResolvedValueOnce(result({ places: [], total: 0 }))
      const w = await board()
      expect(hidden(w)).toBe(false)
      expect(w.find('[data-test="places-results"]').exists()).toBe(false)
      await w.findAll('button').find((b) => b.text() === 'Try again')!.trigger('click')
      await flushPromises()
      expect(w.text()).toContain('Nothing found here')
      expect(hidden(w)).toBe(false)
    })

    it('opens the list by itself where the map cannot be drawn', async () => {
      const w = await board()
      mapStatus.value = 'unsupported'
      await nextTick()
      expect(hidden(w)).toBe(false)
    })
  })

  it('opens the map a chat linked to', async () => {
    query.value = { result: 'abcdef12' }
    api.result.mockResolvedValue(result({ around: 'Eiffel Tower' }))
    const w = await board()
    expect(w.get('[data-test="places-centre"]').text()).toBe('Eiffel Tower')
    expect(api.find).not.toHaveBeenCalled()
  })
})
