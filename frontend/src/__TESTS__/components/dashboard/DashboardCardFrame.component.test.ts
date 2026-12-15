import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, inject, nextTick } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import DashboardCardFrame from '../../../components/dashboard/DashboardCardFrame.vue'
import Panel from '../../../components/common/layout/Panel.vue'
import { useCardSize } from '../../../composables/dashboard/useCardSize'
import { DASHBOARD_CARD_VISIBLE } from '../../../constants/dashboard'
import { fakeMatchMedia } from '../../helpers/fakeMatchMedia'
import type { DashboardCardDef } from '../../../types/dashboard'

const Probe = defineComponent({
  setup() {
    const size = useCardSize()
    return () => h('div', { 'data-test': 'probe' }, [size.value, h(Panel, { title: 'Inner' }, () => 'inside')])
  },
})
const Seen = defineComponent({ setup() { const v = inject(DASHBOARD_CARD_VISIBLE)!; return () => h('div', { 'data-test': 'seen' }, String(v.value)) } })
const seenDef: DashboardCardDef = { id: 'seen', source: 'network', title: 'Seen card', component: Seen, cols: 4, rows: 1, control: () => ({ name: 'network' }) }
let intersect: ((on: boolean) => void) | undefined
class FakeIntersection {
  constructor(cb: IntersectionObserverCallback) { intersect = (on) => cb([{ isIntersecting: on } as IntersectionObserverEntry], this as unknown as IntersectionObserver) }
  observe() {}
  disconnect() {}
}
const def: DashboardCardDef = { id: 'probe', source: 'network', title: 'Probe card', component: Probe, cols: 4, rows: 1, control: () => ({ name: 'network' }) }

let resize: ((width: number) => void) | undefined
class FakeObserver {
  constructor(cb: ResizeObserverCallback) { resize = (width) => cb([{ contentRect: { width } } as ResizeObserverEntry], this as unknown as ResizeObserver) }
  observe() {}
  disconnect() {}
}

const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div />' } }, { path: '/network', name: 'network', component: { template: '<div />' } }] })

function show(props: Partial<{ arrange: boolean; pinned: boolean; onHome: boolean; first: boolean; last: boolean; destinations: { value: string; label: string }[] }> = {}) {
  return mount(DashboardCardFrame, { props: { def, placement: { id: 'probe', cols: 4, rows: 1 }, arrange: false, first: false, last: false, where: 'main|0', destinations: [], pinned: false, onHome: false, ...props }, global: { plugins: [router] } })
}

let screen: ReturnType<typeof fakeMatchMedia>
beforeEach(() => {
  screen = fakeMatchMedia(1440)
  vi.stubGlobal('ResizeObserver', FakeObserver)
  vi.stubGlobal('matchMedia', screen.matchMedia)
})
afterEach(() => { vi.unstubAllGlobals(); resize = undefined })

describe('DashboardCardFrame', () => {
  it('tells what is inside whether the card is on screen, from one observer of its own', async () => {
    vi.stubGlobal('IntersectionObserver', FakeIntersection)
    const w = mount(DashboardCardFrame, { props: { def: seenDef, placement: { id: 'seen', cols: 4, rows: 1 }, arrange: false, first: true, last: true, where: 'main|0', destinations: [], pinned: false, onHome: false }, global: { plugins: [router] } })
    expect(w.get('[data-test="seen"]').text()).toBe('true') // counts as visible until it is known
    intersect!(false)
    await nextTick()
    expect(w.get('[data-test="seen"]').text()).toBe('false')
    intersect!(true)
    await nextTick()
    expect(w.get('[data-test="seen"]').text()).toBe('true')
  })

  it('draws the title, the source chip and the arrow to the control page', () => {
    const w = show()
    expect(w.text()).toContain('Probe card')
    expect(w.get('[data-test="card-source"]').text()).toBe('NETWORK')
    expect(w.get('[data-test="card-open"]').attributes('aria-label')).toBe('Open Probe card: control and settings')
  })

  it('is the panel: a Panel inside the card draws only its content', () => {
    const w = show()
    expect(w.findAll('section')).toHaveLength(1)
    expect(w.text()).toContain('inside')
    expect(w.text()).not.toContain('Inner')
  })

  it('gives the card the size its own width allows, and only that', async () => {
    const w = show()
    expect(w.get('[data-test="probe"]').text()).toContain('lg') // before it is measured nothing is hidden
    resize!(200)
    await nextTick()
    expect(w.get('[data-test="probe"]').text()).toContain('xs')
    resize!(400)
    await nextTick()
    expect(w.get('[data-test="probe"]').text()).toContain('sm')
    resize!(900)
    await nextTick()
    expect(w.get('[data-test="probe"]').text()).toContain('lg')
  })

  it('shows a card on a phone its full detail whatever its width: it is a full-width block of its own', async () => {
    screen.resize(390)
    const w = show()
    resize!(326)
    await nextTick()
    expect(w.get('[data-test="probe"]').text()).toContain('lg')
    screen.resize(1440)
    await nextTick()
    expect(w.get('[data-test="probe"]').text()).toContain('sm') // back on a wide screen the measured width decides
  })

  it('shows the arrange controls only while arranging', () => {
    expect(show().find('[data-test="card-controls"]').exists()).toBe(false)
    expect(show({ arrange: true }).find('[data-test="card-controls"]').exists()).toBe(true)
  })

  it('emits height, order, pin and remove from the arrange controls, and has no width control (a column sets the width)', async () => {
    const w = show({ arrange: true })
    const choose = (group: string, label: string) => w.get(`[aria-label="${group} of Probe card"]`).findAll('button').find((b) => b.text() === label)!.trigger('click')
    expect(w.find('[aria-label="Width of Probe card"]').exists()).toBe(false)
    await choose('Height', '2×')
    const moves = w.findAll('button[aria-label$="earlier"], button[aria-label$="later"]')
    await moves[0]!.trigger('click')
    await moves[1]!.trigger('click')
    await w.get('[data-test="card-pin"]').trigger('click')
    await w.get('[data-test="card-remove"]').trigger('click')
    expect(w.emitted('resize')).toEqual([[{ rows: 2 }]])
    expect(w.emitted('move')).toEqual([[-1], [1]])
    expect(w.emitted('pin')).toHaveLength(1)
    expect(w.emitted('remove')).toHaveLength(1)
  })

  it('disables moving past either end, and pinning a card Home already has; Home has no pin', () => {
    expect(show({ arrange: true, first: true }).get('button[aria-label^="Move Probe card earlier"]').attributes('disabled')).toBeDefined()
    expect(show({ arrange: true, last: true }).get('button[aria-label^="Move Probe card later"]').attributes('disabled')).toBeDefined()
    const pinned = show({ arrange: true, pinned: true }).get('[data-test="card-pin"]')
    expect(pinned.text()).toBe('On Home')
    expect(pinned.attributes('disabled')).toBeDefined()
    expect(show({ arrange: true, onHome: true }).find('[data-test="card-pin"]').exists()).toBe(false)
  })

  it('offers a Move to list of the places a card can go, and says where the card is now', async () => {
    const destinations = [{ value: 'main|0', label: 'Main · column 1' }, { value: 'main|1', label: 'Main · column 2' }]
    const w = show({ arrange: true, destinations })
    const select = w.get('[data-test="card-move-to"]')
    expect((select.element as HTMLSelectElement).value).toBe('main|0')
    await select.setValue('main|1')
    expect(w.emitted('move-to')).toEqual([['main', 1]])
    expect(show({ arrange: true, destinations: destinations.slice(0, 1) }).find('[data-test="card-move-to"]').exists()).toBe(false)
  })
})
