import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, inject, nextTick } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import DashboardCardFrame from '../../../components/dashboard/DashboardCardFrame.vue'
import Panel from '../../../components/common/layout/Panel.vue'
import { useCardSize } from '../../../composables/dashboard/useCardSize'
import { DASHBOARD_CARD_VISIBLE } from '../../../constants/dashboard'
import { fakeMatchMedia } from '../../helpers/fakeMatchMedia'
import type { DashboardCardDef, DashboardRows } from '../../../types/dashboard'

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

const AT_REST = { editing: false, solo: false, pinned: false, onHome: true }
function show(props: Partial<{ editing: boolean; solo: boolean; pinned: boolean; onHome: boolean; rows: DashboardRows }> = {}) {
  const { rows = 1, ...rest } = props
  return mount(DashboardCardFrame, { props: { def, placement: { id: 'probe', cols: 4, rows }, ...AT_REST, ...rest }, global: { plugins: [router] } })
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
    const w = mount(DashboardCardFrame, { props: { def: seenDef, placement: { id: 'seen', cols: 4, rows: 1 }, ...AT_REST }, global: { plugins: [router] } })
    expect(w.get('[data-test="seen"]').text()).toBe('true') // counts as visible until it is known
    intersect!(false)
    await nextTick()
    expect(w.get('[data-test="seen"]').text()).toBe('false')
    intersect!(true)
    await nextTick()
    expect(w.get('[data-test="seen"]').text()).toBe('true')
  })

  it('draws the title as the link to the control page, the source chip and a pencil that edits the card', async () => {
    const w = show()
    const open = w.get('[data-test="card-open"]')
    expect(open.text()).toBe('Probe card')
    // The visible title names the link; the heading and the card region read the title, not a longer label.
    expect(open.attributes('aria-label')).toBeUndefined()
    expect(open.attributes('title')).toBe('Open Probe card: control and settings')
    expect(open.attributes('href')).toBe('/network')
    expect(w.get('[data-test="card-source"]').text()).toBe('NETWORK')
    expect(w.text()).not.toContain('↗')
    await w.get('[data-test="card-edit"]').trigger('click')
    expect(w.emitted('edit')).toHaveLength(1)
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

  it('holds its actions in the header while it is edited, in place of the link, the chip and the pencil', async () => {
    expect(show().find('[data-test="card-controls"]').exists()).toBe(false)
    const w = show({ editing: true })
    expect(w.find('[data-test="card-open"]').exists()).toBe(false)
    expect(w.find('[data-test="card-edit"]').exists()).toBe(false)
    expect(w.find('[data-test="card-source"]').exists()).toBe(false)
    expect(w.find('[data-test="card-pin"]').exists()).toBe(false) // on Home already
    expect(w.find('[data-test="card-done"]').exists()).toBe(false) // edited with the board, which has its own Done
    await w.get('[data-test="card-remove"]').trigger('click')
    expect(w.emitted('remove')).toHaveLength(1)
  })

  it('drags by the grip with pointer events, and moves by the arrow keys on it', async () => {
    const w = show({ editing: true })
    const grip = w.get('[data-test="card-grip"]')
    expect(grip.attributes('draggable')).toBeUndefined() // pointer events, not the browser's drag and drop
    expect(grip.classes()).toContain('touch-none') // the page keeps scrolling everywhere else on a phone
    await grip.trigger('pointerdown')
    expect(w.emitted('grip')).toHaveLength(1)
    for (const key of ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Enter']) await grip.trigger('keydown', { key })
    expect(w.emitted('grip-key')).toEqual([['up'], ['down'], ['left'], ['right']])
  })

  it('steps its height through Compact, Normal, Tall and Extra tall with − and +, each off at its end', async () => {
    const compact = show({ editing: true, rows: -1 })
    expect(compact.get('[data-test="card-height"]').text()).toBe('Compact')
    expect(compact.get('[data-test="card-shorter"]').attributes('disabled')).toBeDefined()
    await compact.get('[data-test="card-taller"]').trigger('click')
    expect(compact.emitted('resize')).toEqual([[1]])
    const normal = show({ editing: true })
    expect(normal.get('[data-test="card-height"]').text()).toBe('Normal')
    await normal.get('[data-test="card-shorter"]').trigger('click')
    await normal.get('[data-test="card-taller"]').trigger('click')
    expect(normal.emitted('resize')).toEqual([[-1], [2]])
    const tall = show({ editing: true, rows: 2 })
    await tall.get('[data-test="card-taller"]').trigger('click')
    expect(tall.emitted('resize')).toEqual([[3]])
    const extra = show({ editing: true, rows: 3 })
    expect(extra.get('[data-test="card-height"]').text()).toBe('Extra tall')
    expect(extra.get('[data-test="card-taller"]').attributes('disabled')).toBeDefined()
    await extra.get('[data-test="card-shorter"]').trigger('click')
    expect(extra.emitted('resize')).toEqual([[2]])
  })

  it('caps a compact card\'s body (it scrolls), not its header', () => {
    expect(show({ rows: -1 }).get('[data-test="card-body"]').classes()).toContain('dash-card-body--compact')
    expect(show().get('[data-test="card-body"]').classes()).not.toContain('dash-card-body--compact')
  })

  it('offers Pin to Home on another board, and Done and Esc when it is edited on its own', async () => {
    const w = show({ editing: true, solo: true, onHome: false })
    await w.get('[data-test="card-pin"]').trigger('click')
    expect(w.emitted('pin')).toHaveLength(1)
    await w.get('[data-test="card-done"]').trigger('click')
    await w.get('section').trigger('keydown', { key: 'Escape' })
    expect(w.emitted('done')).toHaveLength(2)
    expect(show({ editing: true, onHome: false, pinned: true }).get('[data-test="card-pin"]').attributes('disabled')).toBeDefined()
  })
})
