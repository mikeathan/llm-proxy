import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import DashboardGrid from '../../../components/dashboard/DashboardGrid.vue'
import { moveCardTo, moveWithin } from '../../../domain/dashboardSections'
import { fakeMatchMedia } from '../../helpers/fakeMatchMedia'
import type { DashboardBoard, DashboardCardDef } from '../../../types/dashboard'

const Body = defineComponent({ setup: () => () => h('div', 'body') })
const defs = new Map<string, DashboardCardDef>(
  ['a', 'b', 'c'].map((id) => [id, { id, source: 'network', title: 'Card ' + id, component: Body, cols: 4, rows: 1, control: () => ({ name: 'network' }) }]),
)
const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div />' } }, { path: '/network', name: 'network', component: { template: '<div />' } }] })

const sectioned = (): DashboardBoard => ({
  id: 'network',
  name: 'Network',
  sections: [{ id: 'main', name: 'Garden', columns: [6, 6] }, { id: 'other', name: '', columns: [12] }],
  cards: [
    { id: 'a', cols: 4, rows: 1, section: 'main', column: 0 },
    { id: 'b', cols: 4, rows: 2, section: 'main', column: 0 },
    { id: 'c', cols: 4, rows: 3, section: 'main', column: 1 },
  ],
})

// The grid is driven the way the dashboard drives it: an event edits the board, which flows back in.
function harness(arrange = true, start: DashboardBoard = sectioned()) {
  const board = ref<DashboardBoard>(start)
  const events: Record<string, unknown[][]> = {}
  const record = (name: string) => (...args: unknown[]) => void (events[name] ??= []).push(args)
  const w = mount(
    defineComponent({
      setup: () => () =>
        h(DashboardGrid, {
          board: board.value,
          defs,
          arrange,
          pinned: () => false,
          onMoveTo: (id: string, section: string, column: number, before: string | null) => { record('move-to')(id, section, column, before); board.value = moveCardTo(board.value, id, section, column, before) },
          onRemove: (id: string) => { board.value = { ...board.value, cards: board.value.cards.filter((c) => c.id !== id) } },
          onMoveWithin: (id: string, delta: -1 | 1) => { board.value = moveWithin(board.value, id, delta) },
          onSetColumns: record('set-columns'),
          onRenameSection: record('rename-section'),
          onRemoveSection: record('remove-section'),
          onMoveSection: record('move-section'),
          onAddSection: record('add-section'),
        }),
    }),
    { attachTo: document.body, global: { plugins: [router] } },
  )
  const column = (section: string, index: number) => w.get(`[data-section-column="${section}|${index}"]`)
  const ids = (section: string, index: number) => column(section, index).findAll('[data-card-id]').map((n) => n.attributes('data-card-id'))
  return { w, board, events, column, ids }
}

beforeEach(() => {
  vi.stubGlobal('matchMedia', fakeMatchMedia(1440).matchMedia)
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
})
afterEach(() => vi.unstubAllGlobals())

describe('DashboardGrid sections', () => {
  it('draws each section with its title, its columns at their widths, and the cards in each column in order', () => {
    const { w, ids, column } = harness(false)
    expect(w.get('[data-test="section-title"]').text()).toBe('Garden')
    expect(w.findAll('[data-section]').map((s) => s.attributes('data-section'))).toEqual(['main', 'other'])
    expect(ids('main', 0)).toEqual(['a', 'b'])
    expect(ids('main', 1)).toEqual(['c'])
    expect(column('main', 0).attributes('style')).toContain('--span: 6')
    // Reading shows no controls, no placeholders and no dividers.
    for (const t of ['section-controls', 'empty-column', 'column-divider', 'add-section', 'drag-chip']) expect(w.find(`[data-test="${t}"]`).exists()).toBe(false)
    w.unmount()
  })

  it('reads a board saved without sections as one section of cards dealt into columns', () => {
    const { w, ids } = harness(false, { id: 'network', name: 'Network', cards: [{ id: 'a', cols: 4, rows: 1 }, { id: 'b', cols: 4, rows: 1 }, { id: 'c', cols: 4, rows: 1 }] })
    expect(ids('main', 0)).toEqual(['a', 'c'])
    expect(ids('main', 1)).toEqual(['b'])
    w.unmount()
  })

  it('sets one gap for the cards, sections and dividers from the board\'s spacing', () => {
    const normal = harness(false)
    expect(normal.w.get('[data-test="dashboard-grid"]').attributes('style')).toContain('--dash-gap: 1rem')
    normal.w.unmount()
    const roomy = harness(false, { ...sectioned(), spacing: 'roomy' })
    expect(roomy.w.get('[data-test="dashboard-grid"]').attributes('data-spacing')).toBe('roomy')
    expect(roomy.w.get('[data-test="dashboard-grid"]').attributes('style')).toContain('--dash-gap: 1.75rem')
    roomy.w.unmount()
  })

  it('shows the empty state for a board with no cards while reading', () => {
    const { w } = harness(false, { id: 'network', name: 'Network', cards: [] })
    expect(w.text()).toContain('This board is empty')
    w.unmount()
  })

  it('draws nothing at rest for a column that has cards; an empty one says so, faintly', () => {
    const { w } = harness()
    expect(w.findAll('[data-test="empty-column"]')).toHaveLength(1)
    expect(w.get('[data-section-column="other|0"] [data-test="empty-column"]').text()).toBe('Empty column')
    expect(w.find('.dash-drop').exists()).toBe(false)
    expect(w.find('.dash-column--target').exists()).toBe(false)
    expect(w.find('.dash-cell--line-before, .dash-cell--line-after').exists()).toBe(false)
    w.unmount()
  })
})

describe('DashboardGrid arranging', () => {
  it('moves a card with the arrow keys on its grip: up and down in its column, left and right to the column beside it, focus staying on the grip', async () => {
    const { w, ids } = harness()
    const grip = (id: string) => w.get(`[data-test="card-${id}"] [data-test="card-grip"]`)
    await grip('a').trigger('keydown', { key: 'ArrowDown' })
    await nextTick()
    await nextTick()
    expect(ids('main', 0)).toEqual(['b', 'a'])
    expect(document.activeElement).toBe(grip('a').element)
    // At the end of its column nothing moves.
    await grip('a').trigger('keydown', { key: 'ArrowDown' })
    expect(ids('main', 0)).toEqual(['b', 'a'])
    await grip('a').trigger('keydown', { key: 'ArrowRight' })
    await nextTick()
    await nextTick()
    expect(ids('main', 1)).toEqual(['c', 'a'])
    expect(w.get('[data-test="move-announcement"]').text()).toBe('Card a moved to Garden, column 2, position 2')
    // Right of the last column of a section is the next section.
    await grip('a').trigger('keydown', { key: 'ArrowRight' })
    await nextTick()
    expect(ids('other', 0)).toEqual(['a'])
    w.unmount()
  })

  it('edits one card on its own from its pencil, until Done or a press outside it, while the board reads', async () => {
    const { w } = harness(false)
    expect(w.find('[data-test="card-controls"]').exists()).toBe(false)
    await w.get('[data-test="card-a"] [data-test="card-edit"]').trigger('click')
    await nextTick()
    expect(w.findAll('[data-test="card-controls"]')).toHaveLength(1)
    expect(w.get('[data-card-id="a"]').classes()).toContain('dash-cell--editing')
    expect(document.activeElement).toBe(w.get('[data-test="card-a"] [data-test="card-grip"]').element)
    await w.get('[data-test="card-done"]').trigger('click')
    await nextTick()
    expect(w.find('[data-test="card-controls"]').exists()).toBe(false)
    expect(document.activeElement).toBe(w.get('[data-test="card-a"] [data-test="card-edit"]').element)
    await w.get('[data-test="card-b"] [data-test="card-edit"]').trigger('click')
    document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    await nextTick()
    expect(w.find('[data-test="card-controls"]').exists()).toBe(false)
    w.unmount()
  })

  it('does not make the cell draggable as a whole, only its grip; and a tall or extra tall card is a class (a minimum height)', () => {
    const { w } = harness()
    const cells = w.findAll('.dash-cell')
    expect(cells.some((c) => c.attributes('draggable') === 'true')).toBe(false)
    expect(w.findAll('[data-drag-grip]')).toHaveLength(3)
    expect(cells.map((c) => c.classes('dash-cell--tall'))).toEqual([false, true, false])
    expect(cells.map((c) => c.classes('dash-cell--extra-tall'))).toEqual([false, false, true])
    w.unmount()
  })
})

// Happy-dom does no layout, so the columns and cards are given places: Garden's two columns side by side (y 0-400), the one below them (y 420-560).
const BOXES: Record<string, [number, number, number, number]> = {
  'main|0': [0, 400, 0, 400], 'main|1': [420, 820, 0, 400], 'other|0': [0, 820, 420, 560],
  a: [0, 400, 0, 100], b: [0, 400, 116, 216], c: [420, 820, 0, 100],
}
function stubLayout() {
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    const [left, right, top, bottom] = BOXES[this.dataset.sectionColumn ?? this.dataset.cardId ?? ''] ?? [0, 0, 0, 0]
    return { left, right, top, bottom, width: right - left, height: bottom - top, x: left, y: top } as DOMRect
  })
}
const pointer = (type: string, x: number, y: number) => window.dispatchEvent(new PointerEvent(type, { clientX: x, clientY: y }))
const grab = (w: ReturnType<typeof harness>['w'], id: string) => w.get(`[data-test="card-${id}"] [data-drag-grip]`).trigger('pointerdown', { clientX: 5, clientY: 5, button: 0 })

describe('DashboardGrid dragging by the grip', () => {
  beforeEach(() => {
    stubLayout()
    vi.stubGlobal('requestAnimationFrame', () => 1)
    vi.stubGlobal('cancelAnimationFrame', () => undefined)
  })
  afterEach(() => vi.restoreAllMocks())

  it('shows a chip with the title, tints the column and draws one line before the card the pointer is above, and drops there on release', async () => {
    const { w, ids } = harness()
    await grab(w, 'c')
    pointer('pointermove', 100, 20)
    await nextTick()
    expect(w.get('[data-test="drag-chip"]').text()).toContain('Card c')
    expect(w.get('[data-section-column="main|0"]').classes('dash-column--target')).toBe(true)
    expect(w.findAll('.dash-cell--line-before').map((n) => n.attributes('data-card-id'))).toEqual(['a'])
    expect(w.get('[data-card-id="c"]').classes('opacity-40')).toBe(true)
    pointer('pointerup', 100, 20)
    await nextTick()
    expect(ids('main', 0)).toEqual(['c', 'a', 'b'])
    expect(ids('main', 1)).toEqual([])
    expect(w.find('[data-test="drag-chip"]').exists()).toBe(false)
    expect(w.find('.dash-column--target').exists()).toBe(false)
    w.unmount()
  })

  it('draws the line after the last card when the pointer is below every middle, and drops at the end of that column', async () => {
    const { w, ids } = harness()
    await grab(w, 'c')
    pointer('pointermove', 100, 390)
    await nextTick()
    expect(w.findAll('.dash-cell--line-after').map((n) => n.attributes('data-card-id'))).toEqual(['b'])
    pointer('pointerup', 100, 390)
    await nextTick()
    expect(ids('main', 0)).toEqual(['a', 'b', 'c'])
    w.unmount()
  })

  it('drops into a column that has no card, which lights up while the card is over it', async () => {
    const { w, ids } = harness()
    await grab(w, 'a')
    pointer('pointermove', 300, 500)
    await nextTick()
    expect(w.get('[data-test="empty-column"]').classes('dash-empty--target')).toBe(true)
    pointer('pointerup', 300, 500)
    await nextTick()
    expect(ids('other', 0)).toEqual(['a'])
    expect(w.find('[data-test="empty-column"]').exists()).toBe(false)
    w.unmount()
  })

  it('says where the card went, flashes it, and drops nothing on Escape or on the place it came from', async () => {
    const { w, events } = harness()
    await grab(w, 'a')
    pointer('pointermove', 600, 390)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    pointer('pointerup', 600, 390)
    await grab(w, 'a')
    pointer('pointermove', 100, 20) // before itself: the same place
    pointer('pointerup', 100, 20)
    expect(events['move-to']).toBeUndefined()
    await grab(w, 'a')
    pointer('pointermove', 600, 390)
    pointer('pointerup', 600, 390)
    await nextTick()
    await nextTick()
    expect(w.get('[data-test="move-announcement"]').text()).toBe('Card a moved to Garden, column 2, position 2')
    expect(w.get('[data-card-id="a"]').classes('dash-cell--flash')).toBe(true)
    w.unmount()
  })

  it('does not start from the card itself, only from its grip', async () => {
    const { w, events } = harness()
    await w.get('[data-test="card-a"] h2').trigger('pointerdown', { clientX: 5, clientY: 5, button: 0 })
    pointer('pointermove', 600, 390)
    pointer('pointerup', 600, 390)
    expect(events['move-to']).toBeUndefined()
    w.unmount()
  })
})

describe('DashboardGrid dividers and sections', () => {
  it('has a separator between the columns of a section, at the grid column it sits after, that the arrow keys step', async () => {
    const { w, events } = harness()
    const dividers = w.findAll('[role="separator"]')
    expect(dividers).toHaveLength(1)
    const d = dividers[0]!
    expect(d.attributes('aria-valuenow')).toBe('6')
    expect(d.attributes('aria-valuemin')).toBe('3')
    expect(d.attributes('aria-valuemax')).toBe('9')
    await d.trigger('keydown', { key: 'ArrowRight' })
    await d.trigger('keydown', { key: 'ArrowLeft' })
    await d.trigger('keydown', { key: 'a' })
    expect(events['set-columns']).toEqual([['main', [7, 5]], ['main', [5, 7]]])
    w.unmount()
  })

  it('does not step a divider past the smallest column', async () => {
    const board = sectioned()
    board.sections![0]!.columns = [9, 3]
    const { w, events } = harness(true, board)
    await w.get('[role="separator"]').trigger('keydown', { key: 'ArrowRight' })
    expect(events['set-columns']).toBeUndefined()
    w.unmount()
  })

  it('renames a section in place, and reaches layout, order and removal from one menu; Add section is one thin line', async () => {
    const { w, events } = harness()
    const header = w.findAll('[data-test="section-controls"]')[0]!
    await header.get('[data-test="section-name"]').setValue('Weather')
    const open = async () => { await header.get('[data-test="section-menu"]').trigger('click'); await nextTick() }
    await open()
    expect(w.get('[data-test="section-columns-two"]').text()).toContain('✓') // the current layout is ticked
    await w.get('[data-test="section-columns-three"]').trigger('click')
    await open()
    await w.get('[data-test="section-down"]').trigger('click')
    await open()
    await w.get('[data-test="section-remove"]').trigger('click')
    await w.get('[data-test="add-section"]').trigger('click')
    expect(events['rename-section']).toEqual([['main', 'Weather']])
    expect(events['set-columns']).toEqual([['main', [4, 4, 4]]])
    expect(events['move-section']).toEqual([['main', 1]])
    expect(events['remove-section']).toEqual([['main']])
    expect(events['add-section']).toHaveLength(1)
    await open()
    expect((w.get('[data-test="section-up"]').element as HTMLButtonElement).disabled).toBe(true)
    w.unmount()
  })

  it('cannot remove the only section, and ticks no layout once a divider is off the choices', async () => {
    const board: DashboardBoard = { id: 'network', name: 'Network', sections: [{ id: 'main', name: '', columns: [5, 7] }], cards: [] }
    const { w } = harness(true, board)
    await w.get('[data-test="section-menu"]').trigger('click')
    await nextTick()
    expect((w.get('[data-test="section-remove"]').element as HTMLButtonElement).disabled).toBe(true)
    expect(w.findAll('[data-test^="section-columns-"]').some((n) => n.text().includes('✓'))).toBe(false)
    w.unmount()
  })

  it('shows the widths live while a divider is dragged, snaps to whole grid columns, and saves once on release', async () => {
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(() => ({ left: 0, right: 1200, width: 1200, top: 0, bottom: 400, height: 400, x: 0, y: 0 }) as DOMRect)
    const { w, events } = harness()
    const divider = w.get('[role="separator"]')
    await divider.trigger('pointerdown', { clientX: 600, button: 0 })
    divider.element.dispatchEvent(new PointerEvent('pointermove', { clientX: 410 }))
    await nextTick()
    expect(w.get('[data-test="divider-readout"]').text()).toBe('4 | 8')
    expect(divider.attributes('aria-valuenow')).toBe('4')
    expect(events['set-columns']).toBeUndefined()
    divider.element.dispatchEvent(new PointerEvent('pointerup', { clientX: 410 }))
    await nextTick()
    expect(events['set-columns']).toEqual([['main', [4, 8]]])
    expect(w.find('[data-test="divider-readout"]').exists()).toBe(false)
    vi.restoreAllMocks()
    w.unmount()
  })
})

describe('DashboardGrid keyboard focus', () => {
  it.each([
    ['a card in the middle', 'b', 'c'],
    ['the last card', 'c', 'b'],
  ])('puts focus on a neighbour\'s grip after %s is removed', async (_name, removed, focused) => {
    const { w } = harness()
    await w.get(`[data-test="card-${removed}"] [data-test="card-remove"]`).trigger('click')
    await nextTick()
    await nextTick()
    expect(w.find(`[data-test="card-${removed}"]`).exists()).toBe(false)
    expect(document.activeElement).toBe(w.get(`[data-test="card-${focused}"] [data-test="card-grip"]`).element)
    w.unmount()
  })

  it('puts focus on the board itself when the only card is removed, so it does not fall to the page', async () => {
    const { w } = harness(true, { id: 'network', name: 'Network', sections: [{ id: 'main', name: 'Garden', columns: [12] }], cards: [{ id: 'a', cols: 4, rows: 1, section: 'main', column: 0 }] })
    await w.get('[data-test="card-a"] [data-test="card-remove"]').trigger('click')
    await nextTick()
    await nextTick()
    expect(document.activeElement).toBe(w.get('[data-test="dashboard-grid"]').element)
    w.unmount()
  })

  it('keeps focus on the section\'s menu button after the section moves', async () => {
    const { w } = harness()
    await w.get('[data-section="main"] [data-test="section-menu"]').trigger('click')
    await nextTick()
    await w.get('[data-test="section-down"]').trigger('click')
    await nextTick()
    await nextTick()
    expect(document.activeElement).toBe(w.get('[data-section="main"] [data-test="section-menu"]').element)
    w.unmount()
  })
})
