import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import DashboardGrid from '../../../components/dashboard/DashboardGrid.vue'
import { addSection } from '../../../domain/dashboardGrid'
import type { DashboardBoard, DashboardCardDef, DashboardPlacement } from '../../../types/dashboard'

const Body = defineComponent({ setup: () => () => h('div', 'body') })
const defs = new Map<string, DashboardCardDef>(
  ['a', 'b', 'c'].map((id) => [id, { id, source: 'network', title: 'Card ' + id, component: Body, cols: 4, rows: 1, control: () => ({ name: 'network' }) }]),
)
const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div />' } }, { path: '/network', name: 'network', component: { template: '<div />' } }] })
const card = (id: string, x: number, cols: number, h: number, section = 'main'): DashboardPlacement => ({ id, x, cols, h, rows: 1, section })
const tabbed = (): DashboardBoard => ({
  id: 'network', name: 'Network', grid: true,
  sections: [{ id: 'main', name: 'Garden', columns: [12] }, { id: 'other', name: '', columns: [12] }],
  cards: [card('a', 0, 6, 4), card('b', 6, 6, 4), card('c', 0, 4, 3, 'other')],
})
const single = (cards: DashboardPlacement[]): DashboardBoard => ({ id: 'network', name: 'Network', grid: true, sections: [{ id: 'main', name: '', columns: [12] }], cards })

// The grid is driven the way the dashboard drives it: an event edits the board, which flows back in.
function harness(arrange = true, start: DashboardBoard = tabbed(), openTab: string | null = null) {
  const board = ref<DashboardBoard>(start)
  const tab = ref<string | null>(openTab)
  const edits = vi.fn()
  const w = mount(
    defineComponent({
      setup: () => () =>
        h(DashboardGrid, {
          board: board.value, defs, arrange, pinned: () => false, tab: tab.value,
          onEdit: (apply: (b: DashboardBoard) => DashboardBoard) => { edits(); board.value = apply(board.value) },
          onRemove: (id: string) => { board.value = { ...board.value, cards: board.value.cards.filter((c) => c.id !== id) } },
          onOpenTab: (id: string | null) => { tab.value = id },
          onAddTab: () => { board.value = addSection(board.value); tab.value = board.value.sections!.slice(-1)[0]!.id },
        }),
    }),
    { attachTo: document.body, global: { plugins: [router] } },
  )
  const of = (id: string) => board.value.cards.find((c) => c.id === id)!
  const ids = () => w.findAll('[data-card-id]').map((n) => n.attributes('data-card-id'))
  const part = (id: string, test: string) => w.get(`[data-test="card-${id}"] [data-test="${test}"]`)
  const settle = async () => { await nextTick(); await nextTick(); await nextTick() }
  return { w, board, tab, edits, of, ids, part, settle }
}

beforeEach(() => vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} }))
afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = '' })

describe('DashboardGrid reading', () => {
  it('shows every tab under its name on All, and only one once it is opened', async () => {
    const { w, ids, tab } = harness(false)
    expect(w.findAll('[data-test="section-title"]').map((n) => n.text())).toEqual(['Garden', 'Tab 2'])
    expect(ids()).toEqual(['a', 'b', 'c'])
    await w.findAll('[data-test="card-tab"]')[1]!.trigger('click')
    expect(tab.value).toBe('other')
    expect(ids()).toEqual(['c'])
    expect(w.find('[data-test="section-title"]').exists()).toBe(false) // the strip names it already
    await w.get('[data-test="card-tab-all"]').trigger('click')
    expect(ids()).toEqual(['a', 'b', 'c'])
    for (const t of ['tab-controls', 'card-controls', 'card-corner', 'landing']) expect(w.find(`[data-test="${t}"]`).exists()).toBe(false)
  })

  it('shows no strip on a board without tabs', () => {
    expect(harness(false, single([card('a', 0, 12, 3)])).w.find('[data-test="card-tabs"]').exists()).toBe(false)
  })

  it('draws a card at its column, width and height with the board\'s own gap', () => {
    const { w } = harness(false, { ...tabbed(), spacing: 'roomy' })
    const style = w.get('[data-card-id="b"]').attributes('style')!
    expect(style).toContain('6 * (100% + 28px) / 12')
    expect(style).toContain(`height: ${4 * 56 + 3 * 28}px`)
    expect(w.get('[data-test="dashboard-grid"]').attributes('data-spacing')).toBe('roomy')
  })

  it('reads a board saved before the grid', () => {
    const { ids } = harness(false, { id: 'network', name: 'Network', cards: [{ id: 'a', cols: 4, rows: 1 }, { id: 'b', cols: 4, rows: 2 }] })
    expect(ids()).toEqual(['a', 'b'])
  })

  it('says a board with no cards is empty', () => {
    expect(harness(false, { id: 'network', name: 'Network', cards: [] }).w.text()).toContain('This board is empty')
  })
})

describe('DashboardGrid sizing and moving with buttons and keys', () => {
  it('makes a card smaller and larger, its height with it', async () => {
    const { w, of, part, settle } = harness()
    await part('a', 'card-smaller').trigger('click')
    expect(of('a')).toMatchObject({ cols: 4, h: 3 })
    expect(part('a', 'card-width').text()).toBe('1/3')
    await part('a', 'card-larger').trigger('click')
    await settle()
    expect(of('a').cols).toBe(6)
    expect(w.get('[data-test="move-announcement"]').text()).toContain('Card a: 1/2 wide')
  })

  it('sizes by a column or a row with the arrow keys on the corner', async () => {
    const { of, part } = harness()
    await part('a', 'card-corner').trigger('keydown', { key: 'ArrowLeft' })
    await part('a', 'card-corner').trigger('keydown', { key: 'ArrowDown' })
    expect(of('a')).toMatchObject({ cols: 5, h: 5 })
  })

  it('moves with the arrow keys on the grip, focus staying on it, and says where the card went', async () => {
    const { w, of, part, settle } = harness()
    await part('c', 'card-grip').trigger('keydown', { key: 'ArrowRight' })
    await settle()
    expect(of('c').x).toBe(1)
    expect(document.activeElement).toBe(part('c', 'card-grip').element)
    expect(w.get('[data-test="move-announcement"]').text()).toBe('Card c moved to Tab 2, position 1')
  })
})

// Happy-dom does no layout, so the grids, tabs and cards are given places: a board 1184 px wide (a column and its gap are 100 px).
const BOXES: Record<string, [number, number, number, number]> = {
  main: [0, 1184, 100, 372], other: [0, 1184, 450, 650], 'tab:other': [100, 200, 0, 40],
  a: [0, 584, 100, 372], b: [600, 1184, 100, 372], c: [0, 384, 450, 650],
}
const pointer = (type: string, x: number, y: number) => window.dispatchEvent(new PointerEvent(type, { clientX: x, clientY: y }))

describe('DashboardGrid dragging', () => {
  beforeEach(() => {
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const key = this.dataset.tabId ? `tab:${this.dataset.tabId}` : (this.dataset.grid ?? this.dataset.cardId ?? '')
      const [left, right, top, bottom] = BOXES[key] ?? [0, 0, 0, 0]
      return { left, right, top, bottom, width: right - left, height: bottom - top, x: left, y: top } as DOMRect
    })
    vi.stubGlobal('requestAnimationFrame', () => 1)
    vi.stubGlobal('cancelAnimationFrame', () => undefined)
  })
  afterEach(() => vi.restoreAllMocks())
  const grab = (h: ReturnType<typeof harness>, id: string, what: string, x: number, y: number) => h.part(id, what).trigger('pointerdown', { clientX: x, clientY: y, button: 0 })

  it('shows where the card would land while it is held, and saves once on release', async () => {
    const t = harness()
    await grab(t, 'c', 'card-grip', 10, 460)
    pointer('pointermove', 310, 110)
    await nextTick()
    expect(t.w.get('[data-section="main"]').find('[data-test="landing"]').exists()).toBe(true)
    expect(t.w.get('[data-card-id="c"]').classes()).toContain('dash-cell--moving')
    expect(t.edits).not.toHaveBeenCalled()
    pointer('pointerup', 310, 110)
    await t.settle()
    expect(t.edits).toHaveBeenCalledTimes(1)
    expect(t.of('c')).toMatchObject({ section: 'main', x: 3 })
    expect(t.w.find('[data-test="landing"]').exists()).toBe(false)
    expect(t.w.get('[data-card-id="c"]').classes()).toContain('dash-cell--flash')
  })

  it('moves the card to a tab it is dropped on, which lights up under it', async () => {
    const t = harness()
    await grab(t, 'a', 'card-grip', 10, 110)
    pointer('pointermove', 150, 20)
    await nextTick()
    expect(t.w.get('[data-tab-id="other"]').classes()).toContain('is-over')
    pointer('pointerup', 150, 20)
    await nextTick()
    expect(t.of('a').section).toBe('other')
  })

  it('changes nothing on Escape or on a tap', async () => {
    const t = harness()
    await grab(t, 'a', 'card-grip', 10, 110)
    pointer('pointermove', 700, 500)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    pointer('pointerup', 700, 500)
    await grab(t, 'a', 'card-grip', 10, 110)
    pointer('pointerup', 11, 111)
    expect(t.edits).not.toHaveBeenCalled()
  })

  it('gives up only the drag on Escape while one card is edited: a second Escape ends its edit', async () => {
    const t = harness(false)
    await t.part('a', 'card-edit').trigger('click')
    await grab(t, 'a', 'card-grip', 10, 110)
    pointer('pointermove', 700, 500)
    await nextTick()
    await t.part('a', 'card-grip').trigger('keydown', { key: 'Escape' })
    expect(t.w.find('.dash-cell--moving').exists()).toBe(false)
    expect(t.w.find('[data-test="card-controls"]').exists()).toBe(true)
    await t.part('a', 'card-grip').trigger('keydown', { key: 'Escape' })
    expect(t.w.find('[data-test="card-controls"]').exists()).toBe(false)
    expect(t.edits).not.toHaveBeenCalled()
  })

  it('sizes the card by its corner, live, to whole columns and rows', async () => {
    const t = harness()
    await grab(t, 'a', 'card-corner', 580, 370)
    pointer('pointermove', 380, 520)
    await nextTick()
    expect(t.w.get('[data-card-id="a"]').attributes('style')).toContain('4 * (100% + 16px) / 12 - 16px')
    expect(t.edits).not.toHaveBeenCalled()
    pointer('pointerup', 380, 520)
    expect(t.of('a')).toMatchObject({ cols: 4, h: 6 })
  })

  it('leaves a card that fits its content fitted while only its width is dragged', async () => {
    const start = tabbed()
    delete start.cards[0]!.h
    const t = harness(true, start)
    await grab(t, 'a', 'card-corner', 580, 370)
    pointer('pointermove', 380, 375)
    pointer('pointerup', 380, 375)
    expect(t.of('a').cols).toBe(4)
    expect(t.of('a').h).toBeUndefined()
  })
})

describe('DashboardGrid tabs while editing', () => {
  it('adds a tab, names it, orders it and removes it with its cards kept', async () => {
    const { w, board, tab, settle } = harness()
    await w.findComponent(DashboardGrid).vm.addTab() // the edit bar's Add tab
    await settle()
    expect(tab.value).toBe('section-3')
    expect(w.get('[data-test="empty-tab"]').text()).toContain('Press Add card')
    expect(document.activeElement).toBe(w.get('[data-test="tab-name"]').element)
    await w.get('[data-test="tab-name"]').setValue('Radio')
    expect(board.value.sections!.map((s) => s.name)).toEqual(['Garden', '', 'Radio'])
    const menu = async (item: string) => { await w.findAll('[data-test="tab-menu"]').slice(-1)[0]!.trigger('click'); await nextTick(); await w.get(`[data-test="${item}"]`).trigger('click') }
    await menu('tab-earlier')
    expect(board.value.sections!.map((s) => s.name)).toEqual(['Garden', 'Radio', ''])
    await menu('tab-remove')
    expect(board.value.sections).toHaveLength(2)
    expect(tab.value).toBeNull() // the open tab is gone, so all of them show
    expect(board.value.cards).toHaveLength(3)
  })
})

describe('DashboardGrid focus and editing one card', () => {
  it('edits one card on its own from its pencil, until Done or a press outside it, while the board reads', async () => {
    const { w, part } = harness(false)
    await part('a', 'card-edit').trigger('click')
    await nextTick()
    expect(w.findAll('[data-test="card-controls"]')).toHaveLength(1)
    expect(document.activeElement).toBe(part('a', 'card-grip').element)
    await w.get('[data-test="card-done"]').trigger('click')
    await nextTick()
    expect(document.activeElement).toBe(part('a', 'card-edit').element)
    await part('b', 'card-edit').trigger('click')
    document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    await nextTick()
    expect(w.find('[data-test="card-controls"]').exists()).toBe(false)
  })

  it.each([['the first card', 'a', 'b'], ['the last card', 'c', 'b']])('puts focus on a neighbour\'s grip after %s is removed', async (_name, removed, focused) => {
    const { w, part, settle } = harness()
    await part(removed, 'card-remove').trigger('click')
    await settle()
    expect(w.find(`[data-test="card-${removed}"]`).exists()).toBe(false)
    expect(document.activeElement).toBe(part(focused, 'card-grip').element)
  })

  it('puts focus on the board itself when the only card is removed, so it does not fall to the page', async () => {
    const { w, part, settle } = harness(true, single([card('a', 0, 12, 3)]))
    await part('a', 'card-remove').trigger('click')
    await settle()
    expect(document.activeElement).toBe(w.get('[data-test="dashboard-grid"]').element)
  })
})
