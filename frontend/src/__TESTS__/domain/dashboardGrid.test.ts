import { describe, expect, it } from 'vitest'
import { addSection, arrangeBoard, dropSpot, isHalf, keySpot, layoutCards, moveSection, moveToSection, nextWidth, placeCard, pxToRows, removeSection, renameSection, rowsToPx, scaleCard, sectionName, sectionsOf, setNarrow, settleBoard, sizeCard, tidyBoard } from '../../domain/dashboardGrid'
import { MAX_CARD_HEIGHT, MAX_SECTIONS, MIN_CARD_HEIGHT } from '../../constants/dashboard'
import type { DashboardBoard, DashboardPlacement, GridView } from '../../types/dashboard'

const WIDE: GridView = { mode: 'wide', gap: 16 }
const PHONE: GridView = { mode: 'phone', gap: 16 }
const card = (id: string, x: number, cols: number, h?: number, section = 'main'): DashboardPlacement => ({ id, x, cols, rows: 1, section, ...(h ? { h } : {}) })
const board = (cards: DashboardPlacement[], tabs = ['main']): DashboardBoard => ({ id: 'home', name: 'Home', grid: true, sections: tabs.map((id) => ({ id, name: '', columns: [12] })), cards })
const none = new Map<string, number>()
const at = (b: DashboardBoard, id: string) => b.cards.find((c) => c.id === id)!
const idsIn = (b: DashboardBoard, tab: string) => b.cards.filter((c) => c.section === tab).map((c) => c.id)

describe('laying cards out', () => {
  it('puts each card as high as the cards above it in its columns allow, so none overlap and removing one leaves no hole', () => {
    const cards = [card('a', 0, 6, 4), card('b', 6, 6, 2), card('c', 6, 6, 2), card('d', 0, 12, 2)]
    const { rects } = layoutCards(cards, none, WIDE)
    expect(rects.get('c')!.top).toBe(rowsToPx(2, 16) + 16)
    expect(rects.get('d')!.top).toBe(rowsToPx(4, 16) + 16)
    const without = layoutCards(cards.filter((c) => c.id !== 'b'), none, WIDE).rects
    expect(without.get('c')!.top).toBe(0)
  })

  it('makes two short cards and their gap as high as one card twice their height, at every spacing', () => {
    for (const gap of [8, 16, 28]) {
      expect(rowsToPx(3, gap) * 2 + gap).toBe(rowsToPx(6, gap))
      expect(pxToRows(rowsToPx(7, gap), gap)).toBe(7)
    }
  })

  it('keeps a dragged height within what a card can be', () => {
    expect(pxToRows(-50, 16)).toBe(MIN_CARD_HEIGHT)
    expect(pxToRows(99999, 16)).toBe(MAX_CARD_HEIGHT)
  })

  it('ends a card that fits its content level with its neighbour over a small gap, not over a large one, and leaves a height that was chosen', () => {
    const heights = new Map([['a', 300], ['b', 220], ['c', 60]])
    const { rects } = layoutCards([card('a', 0, 4), card('b', 4, 4), card('c', 8, 4)], heights, WIDE)
    expect(rects.get('b')!.height).toBe(300)
    expect(rects.get('c')!.height).toBe(60)
    expect(layoutCards([card('a', 0, 4), card('b', 4, 4, 2)], heights, WIDE).rects.get('b')!.height).toBe(rowsToPx(2, 16))
  })

  it('shares two tracks on a phone: small cards pair up, an odd one takes the row, and heights fit the content', () => {
    const heights = new Map(['a', 'b', 'c', 'd'].map((id) => [id, 100]))
    const { rects } = layoutCards([card('a', 0, 3, 9), card('b', 3, 3), card('c', 6, 3), card('d', 0, 8)], heights, PHONE)
    expect([rects.get('a')!.x, rects.get('b')!.x]).toEqual([0, 1])
    expect(rects.get('a')!.top).toBe(rects.get('b')!.top)
    expect(rects.get('a')!.height).toBe(100)
    expect(rects.get('c')!.cols).toBe(2)
    expect(rects.get('d')!.cols).toBe(2)
  })

  it('follows the width the owner chose for a phone over the one the card has on the grid', () => {
    expect(isHalf(card('a', 0, 12), 'phone')).toBe(false)
    expect(isHalf({ ...card('a', 0, 12), narrow: 'half' }, 'phone')).toBe(true)
    expect(isHalf({ ...card('a', 0, 3), narrow: 'full' }, 'phone')).toBe(false)
    expect(isHalf(card('a', 0, 6), 'medium')).toBe(true)
    expect(isHalf(card('a', 0, 3), 'wide')).toBe(false)
  })
})

describe('reading a board saved before the grid', () => {
  const old: DashboardBoard = {
    id: 'home', name: 'Home',
    sections: [{ id: 's1', name: 'Garden', columns: [8, 4] }, { id: 's2', name: '', columns: [6, 6] }, { id: 's3', name: 'Radio', columns: [12] }],
    cards: [
      { id: 'a', cols: 4, rows: 1, section: 's1', column: 0 }, { id: 'b', cols: 4, rows: -1, section: 's1', column: 1 },
      { id: 'c', cols: 4, rows: 2, section: 's2', column: 1 }, { id: 'd', cols: 4, rows: 1, section: 's3', column: 0 },
    ],
  }

  it('makes columns into places and widths, and a titled section with the untitled ones under it one tab', () => {
    const b = settleBoard(old)
    expect(b.sections!.map((s) => [s.id, s.name, s.columns])).toEqual([['s1', 'Garden', [12]], ['s3', 'Radio', [12]]])
    expect(b.cards.map((c) => [c.id, c.section, c.x, c.cols])).toEqual([['a', 's1', 0, 8], ['b', 's1', 8, 4], ['c', 's1', 6, 6], ['d', 's3', 0, 12]])
    expect(at(b, 'b').h).toBeGreaterThan(0) // compact was a capped height
    expect(at(b, 'c').h).toBeUndefined() // tall was only a least height
    expect(b.cards.every((c) => c.rows === 1 && c.column === undefined)).toBe(true)
  })

  it('packs a board with no sections in the order and widths it has', () => {
    const b = settleBoard({ id: 'home', name: 'Home', cards: [{ id: 'a', cols: 8, rows: 1 }, { id: 'b', cols: 4, rows: 1 }, { id: 'c', cols: 12, rows: 1 }] })
    expect(b.cards.map((c) => [c.id, c.x, c.cols])).toEqual([['a', 0, 8], ['b', 8, 4], ['c', 0, 12]])
  })

  it('returns a grid board as it is, and gives a card without a place one in the tab asked for', () => {
    const b = board([card('a', 0, 6, 2), card('z', 0, 12, 2, 'two')], ['main', 'two'])
    expect(settleBoard(b)).toBe(b)
    const added = settleBoard({ ...b, cards: [...b.cards, { id: 'new', cols: 4, rows: 1 }] }, 'two')
    expect(at(added, 'new')).toMatchObject({ section: 'two', x: 0 })
    expect(at(settleBoard({ ...b, cards: [...b.cards, { id: 'new', cols: 4, rows: 1 }] }), 'new')).toMatchObject({ section: 'main', x: 6 })
  })

  it('puts a card that runs off the grid, or names a tab that is gone, in a real place', () => {
    const b = settleBoard(board([card('a', 10, 6), card('b', 0, 4, 2, 'gone')]))
    for (const c of b.cards) expect([c.section, c.x! + c.cols <= 12]).toEqual(['main', true])
  })
})

describe('moving a card', () => {
  const three = board([card('a', 0, 6, 4), card('b', 6, 6, 4), card('c', 0, 6, 4)])

  it('lands before the card whose middle is below it in the columns it covers, at the nearest column', () => {
    const spot = dropSpot(three.cards, at(three, 'c'), { x: 5.6, y: 10 }, none, WIDE)
    expect(spot).toEqual({ x: 6, order: ['a', 'c', 'b'] })
    const moved = placeCard(three, 'c', 'main', spot)
    expect(layoutCards(moved.cards, none, WIDE).rects.get('c')).toMatchObject({ x: 6, top: 0 })
    expect(layoutCards(moved.cards, none, WIDE).rects.get('b')!.top).toBeGreaterThan(0)
  })

  it('stays on the grid however far it is dragged', () => {
    expect(dropSpot(three.cards, at(three, 'a'), { x: 40, y: 0 }, none, WIDE).x).toBe(6)
    expect(dropSpot(three.cards, at(three, 'a'), { x: -9, y: 0 }, none, WIDE).x).toBe(0)
  })

  it('moves with the arrow keys: a column to the side, past the next card up or down, and nowhere at an edge', () => {
    expect(keySpot(three.cards, 'a', 'left', none, WIDE)).toBeNull()
    expect(keySpot(three.cards, 'a', 'right', none, WIDE)!.x).toBe(1)
    expect(keySpot(three.cards, 'a', 'up', none, WIDE)).toBeNull()
    const down = placeCard(three, 'a', 'main', keySpot(three.cards, 'a', 'down', none, WIDE)!)
    expect(layoutCards(down.cards, none, WIDE).rects.get('c')!.top).toBe(0)
    expect(keySpot(three.cards, 'gone', 'down', none, WIDE)).toBeNull()
  })

  it('on a phone moves one place earlier or later', () => {
    expect(keySpot(three.cards, 'b', 'up', none, PHONE)!.order).toEqual(['b', 'a', 'c'])
    expect(keySpot(three.cards, 'b', 'right', none, PHONE)!.order).toEqual(['a', 'c', 'b'])
  })

  it('changes nothing when the card is put back where it was, and keeps the place of a card the screen does not show', () => {
    expect(placeCard(three, 'a', 'main', { x: 0, order: ['a', 'b', 'c'] })).toBe(three)
    const hidden = board([card('a', 0, 6), card('off', 6, 6), card('b', 0, 6)])
    expect(idsIn(placeCard(hidden, 'b', 'main', { x: 0, order: ['b', 'a'] }), 'main')).toEqual(['b', 'off', 'a'])
  })

  it('moves to another tab where it sits highest, and not to one that does not exist', () => {
    const b = board([card('a', 0, 6, 4), card('z', 0, 6, 4, 'two')], ['main', 'two'])
    expect(at(moveToSection(b, 'a', 'two'), 'a')).toMatchObject({ section: 'two', x: 6 })
    expect(moveToSection(b, 'a', 'nope')).toBe(b)
    expect(moveToSection(b, 'a', 'main')).toBe(b)
  })
})

describe('sizing a card', () => {
  const b = board([card('a', 8, 4, 6), card('fit', 0, 4)])

  it('steps through the widths and stops at each end', () => {
    expect([2, 3, 4, 6, 8, 12].map((w) => nextWidth(w, 1))).toEqual([3, 4, 6, 8, 12, null])
    expect(nextWidth(2, -1)).toBeNull()
    expect(nextWidth(5, -1)).toBe(4) // a width dragged between two steps goes to the nearest one that way
  })

  it('scales the height with the width when the card has one, and leaves a fitted card fitted', () => {
    expect(at(scaleCard(b, 'a', 1), 'a')).toMatchObject({ cols: 6, h: 9, x: 6 }) // moved left to have the room
    expect(at(scaleCard(b, 'fit', 1), 'fit').h).toBeUndefined()
  })

  it('takes any width and height within the limits, and null fits the content again', () => {
    expect(at(sizeCard(b, 'a', { cols: 1, h: 99 }), 'a')).toMatchObject({ cols: 2, h: MAX_CARD_HEIGHT })
    expect(at(sizeCard(b, 'a', { h: null }), 'a').h).toBeUndefined()
    expect(sizeCard(b, 'a', { cols: 4 })).toBe(b)
    expect(sizeCard(b, 'gone', { cols: 4 })).toBe(b)
  })

  it('sets the phone width, and keeps it through later edits', () => {
    const half = setNarrow(b, 'a', 'half')
    expect(at(sizeCard(half, 'a', { cols: 6 }), 'a').narrow).toBe('half')
    expect(setNarrow(half, 'a', 'half')).toBe(half)
  })
})

describe('tabs', () => {
  it('adds up to the limit, renames, orders and names an untitled one by its number', () => {
    let b = board([])
    for (let i = 0; i < MAX_SECTIONS + 2; i++) b = addSection(b)
    expect(b.sections).toHaveLength(MAX_SECTIONS)
    expect(new Set(b.sections!.map((s) => s.id)).size).toBe(MAX_SECTIONS)
    const named = renameSection(b, 'section-2', '  Garden ')
    expect(sectionsOf(named).map((s, i) => sectionName(s.section, i)).slice(0, 3)).toEqual(['Main', 'Garden', 'Tab 3'])
    expect(renameSection(named, 'section-2', 'x'.repeat(99))).toBe(named)
    expect(moveSection(named, 'section-2', -1).sections![0]!.name).toBe('Garden')
    expect(moveSection(named, 'main', -1)).toBe(named)
  })

  it('gives the cards of a removed tab to the one before it (after it, for the first), and keeps the only tab', () => {
    const b = board([card('a', 0, 6), card('z', 6, 6, 3, 'two')], ['main', 'two'])
    expect(idsIn(removeSection(b, 'two'), 'main')).toEqual(['a', 'z'])
    expect(at(removeSection(b, 'two'), 'z')).toMatchObject({ x: 6, h: 3 })
    expect(idsIn(removeSection(b, 'main'), 'two').sort()).toEqual(['a', 'z'])
    expect(removeSection(board([]), 'main').sections).toHaveLength(1)
  })
})

describe('arranging and tidying', () => {
  const b = board([card('a', 0, 4, 2), card('b', 4, 4, 5), card('c', 8, 4), card('z', 5, 3, 2, 'two')], ['main', 'two'])

  it('deals the cards of one tab, or of all, into the columns of a choice; heights and order stay', () => {
    const one = arrangeBoard(b, [[6, 6]], 'main')
    expect(['a', 'b', 'c'].map((id) => [at(one, id).x, at(one, id).cols, at(one, id).h])).toEqual([[0, 6, 2], [6, 6, 5], [0, 6, undefined]])
    expect(at(one, 'z')).toMatchObject({ x: 5, cols: 3 })
    expect(at(arrangeBoard(b, [[12]]), 'z').cols).toBe(12)
    expect(arrangeBoard(b, [[5, 5]])).toBe(b) // not a full row
  })

  it('closes gaps and keeps sizes', () => {
    const tidy = tidyBoard(board([card('a', 7, 4, 3), card('b', 9, 3, 2)]))
    expect(tidy.cards.map((c) => [c.x, c.cols, c.h])).toEqual([[0, 4, 3], [4, 3, 2]])
  })
})
