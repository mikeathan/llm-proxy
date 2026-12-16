import { describe, expect, it } from 'vitest'
import { addSection, arrangeBoard, columnChoices, destinationsOf, moveCardTo, moveSection, moveWithin, removeSection, renameSection, resizeDivider, sectionViews, setColumns, settleBoard } from '../../domain/dashboardSections'
import { MAX_SECTIONS } from '../../constants/dashboard'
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
  it('changes its columns; with fewer of them the cards are dealt out again over the ones left', () => {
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
  it('spreads the cards over the columns again when a section gets more of them', () => {
    const one = setColumns(base(), 'one', [12])
    const two = setColumns(one, 'one', [6, 6])
    expect(ids(two, 'one', 0)).toEqual(['a'])
    expect(ids(two, 'one', 1)).toEqual(['b'])
    const four = board(['a', 'b', 'c', 'd'].map((id) => card(id, { section: 'one', column: 0 })), [{ id: 'one', name: '', columns: [12] }])
    const three = setColumns(four, 'one', [4, 4, 4])
    expect([0, 1, 2].map((c) => ids(three, 'one', c))).toEqual([['a', 'd'], ['b'], ['c']])
  })
  it('keeps every card where it is when only the widths change', () => {
    const b = setColumns(base(), 'one', [8, 4])
    expect(ids(b, 'one', 0)).toEqual(['a'])
    expect(ids(b, 'one', 1)).toEqual(['b'])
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

describe('arranging a whole board', () => {
  const wide = (id: string, extra: Partial<DashboardPlacement> = {}) => card(id, { cols: 12, ...extra })
  const columnsOf = (b: DashboardBoard) => sectionViews(b).map((v) => v.columns.map((c) => c.cards.map((x) => x.placement.id)))

  it('puts full-width cards side by side instead of halving each one in its own section', () => {
    // A board saved before sections reads as one section per full-width card; two columns must not leave every second column empty.
    const b = arrangeBoard(board([wide('a'), wide('b'), wide('c'), wide('d')]), [[6, 6]])
    expect(b.sections!.map((s) => s.columns)).toEqual([[6, 6]])
    expect(columnsOf(b)).toEqual([[['a', 'c'], ['b', 'd']]])
  })
  it('goes from two columns to one and back to two with the cards spread again', () => {
    const start = board([card('a'), card('b'), card('c'), card('d')])
    const back = arrangeBoard(arrangeBoard(arrangeBoard(start, [[6, 6]]), [[12]]), [[6, 6]])
    expect(columnsOf(back)).toEqual([[['a', 'c'], ['b', 'd']]])
  })
  it('deals each card to the shortest column, counting the height of the cards above it', () => {
    const stacked = board([card('a', { rows: 2 }), card('b'), card('c'), card('d')].map((c) => ({ ...c, section: 'one', column: 0 })), [{ id: 'one', name: '', columns: [12] }])
    const b = arrangeBoard(stacked, [[6, 6]])
    expect(columnsOf(b)).toEqual([[['a', 'd'], ['b', 'c']]])
  })
  it('changes nothing when the board is arranged that way already', () => {
    const once = arrangeBoard(board([card('a', { rows: 2 }), card('b'), card('c', { rows: -1 }), card('d'), card('e', { rows: 3 })]), [[4, 4, 4]])
    expect(arrangeBoard(once, [[4, 4, 4]])).toEqual(once)
  })
  it('keeps a titled section, with the untitled ones under it joining it', () => {
    const b = arrangeBoard(
      board([card('a', { section: 's1', column: 0 }), card('b', { section: 's2', column: 0 }), card('c', { section: 'garden', column: 0 }), card('d', { section: 's4', column: 0 })], [
        { id: 's1', name: '', columns: [12] },
        { id: 's2', name: '', columns: [12] },
        { id: 'garden', name: 'Garden', columns: [12] },
        { id: 's4', name: '', columns: [12] },
      ]),
      [[6, 6]],
    )
    expect(b.sections!.map((s) => [s.id, s.name])).toEqual([['s1', ''], ['garden', 'Garden']])
    expect(columnsOf(b)).toEqual([[['a'], ['b']], [['c'], ['d']]])
  })
  it('fills a layout of rows: one card in each column of the first row, the rest dealt in the last', () => {
    const b = arrangeBoard(board(['a', 'b', 'c', 'd', 'e'].map((id) => card(id))), [[6, 6], [12]])
    expect(b.sections!.map((s) => s.columns)).toEqual([[6, 6], [12]])
    expect(columnsOf(b)).toEqual([[['a'], ['b']], [['c', 'd', 'e']]])
    const hero = arrangeBoard(board(['a', 'b', 'c', 'd', 'e'].map((id) => card(id))), [[12], [4, 4, 4]])
    expect(columnsOf(hero)).toEqual([[['a']], [['b', 'e'], ['c'], ['d']]])
    expect(arrangeBoard(hero, [[12], [4, 4, 4]])).toEqual(hero)
  })
  it('makes no empty row when there are too few cards for it', () => {
    const b = arrangeBoard(board([card('a')]), [[6, 6], [12]])
    expect(b.sections!.map((s) => s.columns)).toEqual([[6, 6]])
    expect(arrangeBoard(board([]), [[12], [6, 6]]).sections!.map((s) => s.columns)).toEqual([[12]])
  })
  it('never makes more sections than a board may have', () => {
    const named = Array.from({ length: MAX_SECTIONS }, (_, i) => ({ id: `n${i}`, name: `N${i}`, columns: [12] }))
    const cards = named.flatMap((s) => ['x', 'y', 'z'].map((k) => card(`${s.id}${k}`, { section: s.id, column: 0 })))
    const b = arrangeBoard(board(cards, named), [[6, 6], [12]])
    expect(b.sections!.length).toBe(MAX_SECTIONS)
    expect(b.cards).toHaveLength(cards.length)
  })
})
