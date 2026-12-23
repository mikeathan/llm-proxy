import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, inject, nextTick } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import DashboardCardFrame from '../../../components/dashboard/DashboardCardFrame.vue'
import Panel from '../../../components/common/layout/Panel.vue'
import { useCardSize } from '../../../composables/dashboard/useCardSize'
import { DASHBOARD_CARD_VISIBLE } from '../../../constants/dashboard'
import type { DashboardCardDef, DashboardPlacement, GridMode } from '../../../types/dashboard'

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
type Shown = Partial<{ editing: boolean; solo: boolean; pinned: boolean; onHome: boolean; mode: GridMode; half: boolean; tabs: { id: string; name: string }[]; placement: Partial<DashboardPlacement> }>
function show({ placement, ...rest }: Shown = {}) {
  return mount(DashboardCardFrame, { props: { def, ...AT_REST, ...rest, placement: { id: 'probe', cols: 4, rows: 1, ...placement } }, attachTo: document.body, global: { plugins: [router] } })
}

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', FakeObserver)
})
afterEach(() => { vi.unstubAllGlobals(); resize = undefined; document.body.innerHTML = '' })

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

  it('shows a full-width card on a phone its full detail; a half one goes by its width', async () => {
    const w = show({ mode: 'phone' })
    resize!(326)
    await nextTick()
    expect(w.get('[data-test="probe"]').text()).toContain('lg')
    await w.setProps({ half: true })
    expect(w.get('[data-test="probe"]').text()).toContain('sm')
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

  it('scales with − and +, each off at its end, and says how wide it is', async () => {
    const w = show({ editing: true })
    expect(w.get('[data-test="card-width"]').text()).toBe('1/3')
    await w.get('[data-test="card-smaller"]').trigger('click')
    await w.get('[data-test="card-larger"]').trigger('click')
    expect(w.emitted('scale')).toEqual([[-1], [1]])
    expect(show({ editing: true, placement: { cols: 2 } }).get('[data-test="card-smaller"]').attributes('disabled')).toBeDefined()
    expect(show({ editing: true, placement: { cols: 12 } }).get('[data-test="card-larger"]').attributes('disabled')).toBeDefined()
  })

  it('sizes by its corner, with the pointer and the arrow keys', async () => {
    const w = show({ editing: true })
    const corner = w.get('[data-test="card-corner"]')
    await corner.trigger('pointerdown')
    await corner.trigger('keydown', { key: 'ArrowRight' })
    expect(w.emitted('corner')).toHaveLength(1)
    expect(w.emitted('corner-key')).toEqual([['right']])
  })

  it('on a narrow screen switches between half and full width instead, and has no corner', async () => {
    const w = show({ editing: true, mode: 'phone' })
    for (const id of ['card-smaller', 'card-larger', 'card-corner']) expect(w.find(`[data-test="${id}"]`).exists()).toBe(false)
    await w.get('[data-test="card-narrow"]').trigger('click')
    await w.setProps({ half: true })
    await w.get('[data-test="card-narrow"]').trigger('click')
    expect(w.emitted('narrow')).toEqual([['half'], ['full']])
  })

  it('scrolls its body, not its header, only when it was given a height on the wide grid', () => {
    const scrolls = (s: Shown) => show(s).get('[data-test="card-body"]').element.parentElement!.classList.contains('overflow-y-auto')
    expect(scrolls({ placement: { h: 4 } })).toBe(true)
    expect(scrolls({})).toBe(false)
    expect(scrolls({ placement: { h: 4 }, mode: 'phone' })).toBe(false)
  })

  it('keeps what is done less often in its menu: fit to content, pin to Home, another tab', async () => {
    const w = show({ editing: true, onHome: false, placement: { h: 4 }, tabs: [{ id: 't2', name: 'Radio' }] })
    for (const item of ['card-fit', 'card-pin', 'card-move-to']) {
      await w.get('[data-test="card-more"]').trigger('click')
      await nextTick()
      ;(document.querySelector(`[data-test="${item}"]`) as HTMLElement).click()
      await nextTick()
    }
    expect(w.emitted('fit')).toHaveLength(1)
    expect(w.emitted('pin')).toHaveLength(1)
    expect(w.emitted('move-to')).toEqual([['t2']])
  })

  it('ends on Done and Esc when it is edited on its own', async () => {
    const w = show({ editing: true, solo: true })
    await w.get('[data-test="card-done"]').trigger('click')
    await w.get('section').trigger('keydown', { key: 'Escape' })
    expect(w.emitted('done')).toHaveLength(2)
  })
})
