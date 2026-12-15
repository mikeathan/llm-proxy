import { describe, expect, it } from 'vitest'
import { addSection, columnChoices, destinationsOf, moveCardTo, moveSection, moveWithin, removeSection, renameSection, resizeDivider, sectionViews, setColumns, setColumnsEverywhere, settleBoard } from '../../domain/dashboardSections'
import type { DashboardBoard, DashboardPlacement } from '../../types/dashboard'

const card = (id: string, extra: Partial<DashboardPlacement> = {}): DashboardPlacement => ({ id, cols: 6, rows: 1, ...extra })
const board = (cards: DashboardPlacement[], sections?: DashboardBoard['sections']): DashboardBoard => ({ id: 'home', name: 'Home', cards, ...(sections ? { sections } : {}) })
const ids = (b: DashboardBoard, section: string, column: number) => sectionViews(b).find((s) => s.section.id === section)!.columns[column]!.cards.map((c) => c.placement.id)

describe('a board without sections', () => {
  it('reads as one section of two columns, the cards dealt out in their saved order', () => {
    const b = board([card('garden'), card('weather'), card('fuel'), card('today')])
    const views = sectionViews(b)
    expect(views).toHaveLength(1)
    expect(views[0]!.section.columns).toEqual([6, 6])
    expect(ids(b, views[0]!.section.id, 0)).toEqual(['garden', 'fuel'])
    expect(ids(b, views[0]!.section.id, 1)).toEqual(['weather', 'today'])
  })
  it('keeps a full-width card on its own row: it is a section of one column, and the narrower cards around it are dealt into two', () => {
    const b = board([card('radar', { cols: 12 }), card('a'), card('b'), card('c'), card('wide', { cols: 12 }), card('last')])
    const views = sectionViews(b)
    expect(views.map((v) => v.section.columns)).toEqual([[12], [6, 6], [12], [12]])
    expect(views.map((v) => v.section.id)).toEqual(['main', 'section-2', 'section-3', 'section-4'])
    expect(views.map((v) => v.columns.map((c) => c.cards.map((x) => x.placement.id)))).toEqual([[['radar']], [['a', 'c'], ['b']], [['wide']], [['last']]])
    expect(views.every((v) => v.section.name === '')).toBe(true)
  })
  it('never makes more sections than the limit: the cards past it join the last section', () => {
    const b = board(Array.from({ length: 12 }, (_, i) => card('c' + i, { cols: 12 })))
    const views = sectionViews(b)
    expect(views).toHaveLength(8)
    expect(views[7]!.columns.map((c) => c.cards.map((x) => x.placement.id))).toEqual([['c7', 'c9', 'c11'], ['c8', 'c10']])
  })
  it('is one full-width column while it has fewer than two cards', () => {
    expect(settleBoard(board([card('a')])).sections![0]!.columns).toEqual([12])
    expect(settleBoard(board([])).sections![0]!.columns).toEqual([12])
  })
  it('is left as it was by reading it', () => {
    const b = board([card('a'), card('b')])
    settleBoard(b)
    expect(b.sections).toBeUndefined()
    expect(b.cards[0]!.section).toBeUndefined()
  })
})

describe('a board with sections', () => {
  const two = [{ id: 'one', name: 'One', columns: [6, 6] }, { id: 'two', name: 'Two', columns: [12] }]

  it('puts a card with no place in the shortest column of the first section', () => {
    const b = board([card('a', { section: 'one', column: 0 }), card('b', { section: 'one', column: 0 }), card('new')], two)
    expect(ids(b, 'one', 1)).toEqual(['new'])
  })
  it('keeps a card whose section is gone in the first section, and one past the last column in the last', () => {
    const b = board([card('x', { section: 'gone', column: 1 }), card('y', { section: 'one', column: 5 })], two)
    expect(ids(b, 'one', 1)).toEqual(['x', 'y'])
  })
})

describe('moving a card', () => {
  const sections = [{ id: 'one', name: 'One', columns: [6, 6] }, { id: 'two', name: 'Two', columns: [12] }]
  const start = () => settleBoard(board([card('a', { section: 'one', column: 0 }), card('b', { section: 'one', column: 0 }), card('c', { section: 'one', column: 1 }), card('d', { section: 'two', column: 0 })], sections))

  it('drops it before the card it is dropped on, in another column', () => {
    const b = moveCardTo(start(), 'b', 'one', 1, 'c')
    expect(ids(b, 'one', 0)).toEqual(['a'])
    expect(ids(b, 'one', 1)).toEqual(['b', 'c'])
  })
  it('drops it at the end of a column when there is no card to go before', () => {
    const b = moveCardTo(start(), 'a', 'one', 1, null)
    expect(ids(b, 'one', 1)).toEqual(['c', 'a'])
  })
  it('moves it into another section, even one column that is empty', () => {
    const b = moveCardTo(moveCardTo(start(), 'd', 'one', 1, null), 'a', 'two', 0, null)
    expect(ids(b, 'two', 0)).toEqual(['a'])
    expect(ids(b, 'one', 0)).toEqual(['b'])
  })
  it('changes nothing for a card, section or column that is not there', () => {
    const s = start()
    expect(moveCardTo(s, 'nope', 'one', 0, null)).toBe(s)
    expect(moveCardTo(s, 'a', 'nope', 0, null)).toBe(s)
    expect(moveCardTo(s, 'a', 'one', 7, null)).toBe(s)
  })
  it('moves earlier and later inside its own column only, and stops at the ends', () => {
    const s = start()
    expect(ids(moveWithin(s, 'b', -1), 'one', 0)).toEqual(['b', 'a'])
    expect(ids(moveWithin(s, 'a', 1), 'one', 0)).toEqual(['b', 'a'])
    expect(moveWithin(s, 'a', -1)).toBe(s)
    expect(moveWithin(s, 'b', 1)).toBe(s)
  })
  it('lists where a card can go, by the section name and its column', () => {
    expect(destinationsOf(start()).map((d) => d.label)).toEqual(['One · column 1', 'One · column 2', 'Two'])
    expect(destinationsOf(settleBoard(board([card('a')]))).map((d) => d.label)).toEqual(['Section 1'])
  })
})

describe('sections', () => {
  const base = () => settleBoard(board([card('a', { section: 'one', column: 0 }), card('b', { section: 'one', column: 1 }), card('c', { section: 'two', column: 0 })], [{ id: 'one', name: 'One', columns: [6, 6] }, { id: 'two', name: 'Two', columns: [12] }]))

  it('adds one at the end, up to the limit', () => {
    const b = addSection(base())
    expect(b.sections!.map((s) => s.id)).toEqual(['one', 'two', 'section-3'])
    let full = b
    for (let i = 0; i < 12; i++) full = addSection(full)
    expect(full.sections!.length).toBe(8)
  })
  it('renames one, trimmed, and refuses a name that is too long', () => {
    expect(renameSection(base(), 'one', '  Garden ').sections![0]!.name).toBe('Garden')
    const b = base()
    expect(renameSection(b, 'one', 'x'.repeat(41))).toBe(b)
  })
  it('removes one and moves its cards to the last column of the section beside it; the last one stays', () => {
    const b = removeSection(base(), 'two')
    expect(b.sections!.map((s) => s.id)).toEqual(['one'])
    expect(ids(b, 'one', 1)).toEqual(['b', 'c'])
    const only = removeSection(b, 'one')
    expect(only).toBe(b)
  })
  it('moves one up or down', () => {
    expect(moveSection(base(), 'two', -1).sections!.map((s) => s.id)).toEqual(['two', 'one'])
    const b = base()
    expect(moveSection(b, 'one', -1)).toBe(b)
  })
  it('changes its columns, and gathers the cards of a column that goes into the last one left', () => {
    const b = setColumns(base(), 'one', [12])
    expect(b.sections![0]!.columns).toEqual([12])
    expect(ids(b, 'one', 0)).toEqual(['a', 'b'])
  })
  it('refuses widths that cannot be drawn', () => {
    const b = base()
    expect(setColumns(b, 'one', [2, 10])).toBe(b)
    expect(setColumns(b, 'one', [6, 5])).toBe(b)
    expect(setColumns(b, 'one', [3, 3, 2, 2, 2])).toBe(b)
  })
  it('sets the columns of every section at once, for the layout choices', () => {
    expect(setColumnsEverywhere(base(), [4, 4, 4]).sections!.map((s) => s.columns)).toEqual([[4, 4, 4], [4, 4, 4]])
  })
  it('offers the column choices as widths that add to twelve', () => {
    expect(columnChoices().every((c) => c.widths.reduce((a, b) => a + b, 0) === 12 && c.widths.every((w) => w >= 3))).toBe(true)
  })
})

describe('resizing a divider', () => {
  it('moves width from one column to its neighbour, a whole grid column at a time', () => {
    expect(resizeDivider([6, 6], 0, 2)).toEqual([8, 4])
    expect(resizeDivider([4, 4, 4], 1, -1)).toEqual([4, 3, 5])
  })
  it('stops when a column would be narrower than three', () => {
    expect(resizeDivider([6, 6], 0, 9)).toEqual([9, 3])
    expect(resizeDivider([6, 6], 0, -9)).toEqual([3, 9])
  })
})
