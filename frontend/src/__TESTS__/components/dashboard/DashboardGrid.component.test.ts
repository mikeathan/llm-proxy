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
    { id: 'c', cols: 4, rows: 1, section: 'main', column: 1 },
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
    // Reading shows no controls, no drop zones and no dividers.
    for (const t of ['section-controls', 'drop-zone', 'column-divider', 'add-section']) expect(w.find(`[data-test="${t}"]`).exists()).toBe(false)
    w.unmount()
  })

  it('reads a board saved without sections as one section of cards dealt into columns', () => {
    const { w, ids } = harness(false, { id: 'network', name: 'Network', cards: [{ id: 'a', cols: 4, rows: 1 }, { id: 'b', cols: 4, rows: 1 }, { id: 'c', cols: 4, rows: 1 }] })
    expect(ids('main', 0)).toEqual(['a', 'c'])
    expect(ids('main', 1)).toEqual(['b'])
    w.unmount()
  })

  it('shows the empty state for a board with no cards while reading', () => {
    const { w } = harness(false, { id: 'network', name: 'Network', cards: [] })
    expect(w.text()).toContain('This board is empty')
    w.unmount()
  })

  it('shows every column, an empty one too, as a place to drop while arranging', () => {
    const { w } = harness()
    expect(w.findAll('[data-test="drop-zone"]')).toHaveLength(3)
    w.unmount()
  })
})

describe('DashboardGrid arranging', () => {
  it('moves a card one place at a time inside its column and keeps focus on the button that was pressed', async () => {
    const { w, ids } = harness()
    await w.get('[data-test="card-a"] [data-test="card-inspect"]').trigger('click')
    await w.get('[data-move="later"]').trigger('click')
    await nextTick()
    expect(ids('main', 0)).toEqual(['b', 'a'])
    // Reached the end of the column: "later" is disabled and focus moved to "earlier" so the keyboard is not stranded.
    expect((w.get('[data-move="later"]').element as HTMLButtonElement).disabled).toBe(true)
    expect(document.activeElement).toBe(w.get('[data-move="earlier"]').element)
    w.unmount()
  })

  it('does not make the cell draggable as a whole, only its grip; and a tall card is a class (a minimum height)', () => {
    const { w } = harness()
    const cells = w.findAll('.dash-cell')
    expect(cells.some((c) => c.attributes('draggable') === 'true')).toBe(false)
    expect(w.findAll('[data-drag-grip]')).toHaveLength(3)
    expect(cells.map((c) => c.classes('dash-cell--tall'))).toEqual([false, true, false])
    w.unmount()
  })

  it('drops a card from its grip onto another card to go before it, even in another column', async () => {
    const { w, ids } = harness()
    await w.get('[data-test="card-c"] [data-drag-grip]').trigger('dragstart')
    await w.get('[data-card-id="a"]').trigger('drop')
    expect(ids('main', 0)).toEqual(['c', 'a', 'b'])
    expect(ids('main', 1)).toEqual([])
    w.unmount()
  })

  it('drops a card onto a column, even an empty one in another section, to go to its end', async () => {
    const { w, ids } = harness()
    await w.get('[data-test="card-a"] [data-drag-grip]').trigger('dragstart')
    await w.get('[data-section-column="other|0"]').trigger('drop')
    expect(ids('other', 0)).toEqual(['a'])
    await w.get('[data-test="card-c"] [data-drag-grip]').trigger('dragstart')
    await w.get('[data-section-column="main|0"]').trigger('drop')
    expect(ids('main', 0)).toEqual(['b', 'c'])
    w.unmount()
  })

  it('ignores a drag that did not start on a grip, and a drop on the card itself', async () => {
    const { w, events } = harness()
    await w.get('[data-test="card-a"] [data-test="card-open"]').trigger('dragstart')
    await w.get('[data-card-id="b"]').trigger('drop')
    expect(events['move-to']).toBeUndefined()
    await w.get('[data-test="card-a"] [data-drag-grip]').trigger('dragstart')
    await w.get('[data-card-id="a"]').trigger('drop')
    expect(events['move-to']).toBeUndefined()
    w.unmount()
  })

  it('marks the card a drag is over with the insertion line', async () => {
    const { w } = harness()
    await w.get('[data-test="card-c"] [data-drag-grip]').trigger('dragstart')
    await w.get('[data-card-id="a"]').trigger('dragover')
    expect(w.get('[data-card-id="a"]').classes('dash-cell--over')).toBe(true)
    await w.get('[data-card-id="a"]').trigger('dragend')
    expect(w.find('.dash-cell--over').exists()).toBe(false)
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

  it('renames, orders, re-columns and removes a section from its header, and adds a section', async () => {
    const { w, events } = harness()
    const header = w.findAll('[data-test="section-controls"]')[0]!
    await header.get('[data-test="section-name"]').setValue('Weather')
    await header.get('[data-test="section-columns"]').setValue('three')
    await header.get('[data-test="section-down"]').trigger('click')
    await header.get('[data-test="section-remove"]').trigger('click')
    await w.get('[data-test="add-section"]').trigger('click')
    expect(events['rename-section']).toEqual([['main', 'Weather']])
    expect(events['set-columns']).toEqual([['main', [4, 4, 4]]])
    expect(events['move-section']).toEqual([['main', 1]])
    expect(events['remove-section']).toEqual([['main']])
    expect(events['add-section']).toHaveLength(1)
    expect((header.get('[data-test="section-up"]').element as HTMLButtonElement).disabled).toBe(true)
    w.unmount()
  })

  it('cannot remove the only section, and says Custom once a divider is off the choices', () => {
    const board: DashboardBoard = { id: 'network', name: 'Network', sections: [{ id: 'main', name: '', columns: [5, 7] }], cards: [] }
    const { w } = harness(true, board)
    expect((w.get('[data-test="section-remove"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((w.get('[data-test="section-columns"]').element as HTMLSelectElement).value).toBe('custom')
    w.unmount()
  })
})

describe('DashboardGrid keyboard focus', () => {
  it('keeps the inspector open, and the key on its Move to list, when the card moves to another column and is built again', async () => {
    const { w, ids } = harness()
    await w.get('[data-test="card-c"] [data-test="card-inspect"]').trigger('click')
    ;(w.get('[data-test="card-move-to"]').element as HTMLElement).focus()
    await w.get('[data-test="card-move-to"]').setValue('main|0')
    await nextTick()
    await nextTick()
    expect(ids('main', 0)).toEqual(['a', 'b', 'c'])
    expect(document.activeElement).toBe(w.get('[data-test="card-move-to"]').element)
    expect(w.get('[data-test="card-inspector"]').attributes('aria-label')).toContain('Settings for')
    w.unmount()
  })

  it.each([
    ['a card in the middle', 'b', 'c'],
    ['the last card', 'c', 'b'],
  ])('puts focus on a neighbour\'s Edit button after %s is removed from the inspector', async (_name, removed, focused) => {
    const { w } = harness()
    await w.get(`[data-test="card-${removed}"] [data-test="card-inspect"]`).trigger('click')
    await w.get('[data-test="card-remove"]').trigger('click')
    await nextTick()
    await nextTick()
    expect(w.find(`[data-test="card-${removed}"]`).exists()).toBe(false)
    expect(document.activeElement).toBe(w.get(`[data-test="card-${focused}"] [data-test="card-inspect"]`).element)
    w.unmount()
  })

  it('puts focus on the board itself when the only card is removed, so it does not fall to the page', async () => {
    const { w } = harness(true, { id: 'network', name: 'Network', sections: [{ id: 'main', name: 'Garden', columns: [12] }], cards: [{ id: 'a', cols: 4, rows: 1, section: 'main', column: 0 }] })
    await w.get('[data-test="card-a"] [data-test="card-inspect"]').trigger('click')
    await w.get('[data-test="card-remove"]').trigger('click')
    await nextTick()
    await nextTick()
    expect(document.activeElement).toBe(w.get('[data-test="dashboard-grid"]').element)
    w.unmount()
  })

  it('keeps focus in the section header after a section moves, on the other arrow when this one reached the end', async () => {
    const { w } = harness()
    await w.get('[data-section="main"] [data-test="section-down"]').trigger('click')
    await nextTick()
    expect(document.activeElement).toBe(w.get('[data-section="main"] [data-test="section-down"]').element)
    w.unmount()
  })

  it('leaves the drop boxes to the columns that are empty on a phone', () => {
    const { w } = harness()
    expect(w.findAll('.dash-drop--empty')).toHaveLength(1) // the one section with no card: "other"
    w.unmount()
  })
})
