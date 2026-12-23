import { UNNAMED_TAB, CARD_WIDTHS, COMPACT_HEIGHT, DEFAULT_CARD_HEIGHT, GRID_ROW_PX, GRID_WIDTH, MAIN_SECTION_ID, MAX_BOARD_NAME, MAX_CARD_HEIGHT, MAX_SECTIONS, MAX_STRETCH_PX, MEDIUM_HALF_UP_TO, MIN_CARD_HEIGHT, MIN_CARD_WIDTH, NARROW_TRACKS, PHONE_HALF_UP_TO } from '../constants/dashboard'
import type { CardRect, CardSpotOnGrid, DashboardBoard, DashboardPlacement, DashboardSection, GridKey, GridLayout, GridMode, GridView } from '../types/dashboard'

// A board is a grid of twelve (ADR-0169): each card has its own column (`x`), width (`cols`) and height (`h`, in grid rows; none fits the card to its content).
// Its place down the page is not stored: cards are laid in list order, each as high as the cards above it in its columns allow, so none overlap and a removed
// card leaves no hole. Sections are the board's tabs, each a grid of its own. On a narrower screen the same cards share two tracks. Pure functions: an edit
// returns a new board, or the same one when nothing changes.

const clamp = (v: number, lo: number, hi: number) => Math.min(Math.max(v, lo), hi)
const bySection = (cards: readonly DashboardPlacement[], section: string) => cards.filter((c) => c.section === section)

/** The height in pixels of `rows` grid rows and the gaps between them, so two short cards and their gap end level with one card twice as high. */
export const rowsToPx = (rows: number, gap: number): number => rows * GRID_ROW_PX + (rows - 1) * gap
export const pxToRows = (px: number, gap: number): number => clamp(Math.round((px + gap) / (GRID_ROW_PX + gap)), MIN_CARD_HEIGHT, MAX_CARD_HEIGHT)

// ---- Laying cards out

/** Whether a card takes half the width on a phone or a tablet: the owner's choice, else its width on the grid. */
export function isHalf(card: DashboardPlacement, mode: GridMode): boolean {
  if (mode === 'wide') return false
  if (card.narrow) return card.narrow === 'half'
  return card.cols <= (mode === 'phone' ? PHONE_HALF_UP_TO : MEDIUM_HALF_UP_TO)
}

/** The tracks each card spans when the grid has two. The last of an odd run of half cards takes the whole width, so no half row is left empty. */
function narrowSpans(cards: readonly DashboardPlacement[], mode: GridMode): number[] {
  const spans = cards.map((c) => (isHalf(c, mode) ? 1 : NARROW_TRACKS))
  let run = 0
  spans.forEach((span, i) => {
    run = span === 1 ? run + 1 : 0
    if (run % 2 === 1 && spans[i + 1] !== 1 && cards[i]!.narrow !== 'half') spans[i] = NARROW_TRACKS
  })
  return spans
}

/** Places cards in list order, each as high as it goes. `heights` are the measured heights in pixels of the cards that fit their content. */
function stack(cards: readonly DashboardPlacement[], heights: ReadonlyMap<string, number>, { mode, gap }: GridView): GridLayout {
  const wide = mode === 'wide'
  const spans = wide ? cards.map((c) => c.cols) : narrowSpans(cards, mode)
  const sky = new Array<number>(wide ? GRID_WIDTH : NARROW_TRACKS).fill(0)
  const rects = new Map<string, CardRect>()
  cards.forEach((c, i) => {
    const cols = spans[i]!
    const x = wide ? (c.x ?? 0) : cols === NARROW_TRACKS || sky[0]! <= sky[1]! ? 0 : 1
    const top = Math.max(...sky.slice(x, x + cols))
    const height = wide && c.h ? rowsToPx(c.h, gap) : (heights.get(c.id) ?? rowsToPx(DEFAULT_CARD_HEIGHT, gap))
    rects.set(c.id, { x, cols, top, height })
    sky.fill(top + height + gap, x, x + cols)
  })
  return { rects, height: Math.max(0, Math.max(...sky) - gap) }
}

const overlaps = (a: { x: number; cols: number }, b: { x: number; cols: number }) => a.x < b.x + b.cols && b.x < a.x + a.cols

/**
 * Where each card of one section is drawn. A card that fits its content also takes up a small gap under it, so cards side by side end level;
 * a card the owner gave a height keeps it.
 */
export function layoutCards(cards: readonly DashboardPlacement[], heights: ReadonlyMap<string, number>, view: GridView): GridLayout {
  const { rects, height } = stack(cards, heights, view)
  const all = [...rects.values()]
  for (const c of cards) {
    if (c.h && view.mode === 'wide') continue
    const r = rects.get(c.id)!
    const bottom = r.top + r.height
    const below = all.filter((o) => o !== r && o.top >= bottom && overlaps(o, r)).map((o) => o.top - view.gap)
    const room = Math.min(height, ...below) - bottom
    if (room > 0 && room <= MAX_STRETCH_PX) r.height += room
  }
  return { rects, height }
}

const seenOrder = (cards: readonly DashboardPlacement[], rects: ReadonlyMap<string, CardRect>): DashboardPlacement[] =>
  [...cards].sort((a, b) => rects.get(a.id)!.top - rects.get(b.id)!.top || rects.get(a.id)!.x - rects.get(b.id)!.x)

// The order of a section as it is seen, top to bottom and left to right, once its cards are laid out in the order given.
const settledOrder = (cards: readonly DashboardPlacement[], heights: ReadonlyMap<string, number>, view: GridView): string[] => seenOrder(cards, stack(cards, heights, view).rects).map((c) => c.id)

/** Where a dragged card would land in a section. `cards` are the section's cards; `at` is the card's own top left on a wide grid, and the pointer on a narrow one (x from 0 to 1 across). */
export function dropSpot(cards: readonly DashboardPlacement[], moved: DashboardPlacement, at: { x: number; y: number }, heights: ReadonlyMap<string, number>, view: GridView): CardSpotOnGrid {
  const others = cards.filter((c) => c.id !== moved.id)
  const { rects } = stack(others, heights, view)
  const sorted = seenOrder(others, rects)
  const wide = view.mode === 'wide'
  const card = wide ? { ...moved, x: clamp(Math.round(at.x), 0, GRID_WIDTH - moved.cols) } : moved
  const side = at.x < 0.5 ? 0 : 1
  const next = sorted.findIndex((c) => {
    const r = rects.get(c.id)!
    const across = wide ? overlaps(r, { x: card.x ?? 0, cols: card.cols }) : r.cols === NARROW_TRACKS || r.x === side
    return across && r.top + r.height / 2 > at.y
  })
  sorted.splice(next < 0 ? sorted.length : next, 0, card)
  return { x: card.x ?? 0, order: settledOrder(sorted, heights, view) }
}

/** Where an arrow key puts a card: a column to the side, or past the next card above or below it. On a narrow grid, one place earlier or later. Null at an edge. */
export function keySpot(cards: readonly DashboardPlacement[], id: string, key: GridKey, heights: ReadonlyMap<string, number>, view: GridView): CardSpotOnGrid | null {
  const { rects } = stack(cards, heights, view)
  const sorted = seenOrder(cards, rects)
  const from = sorted.findIndex((c) => c.id === id)
  const card = sorted[from]
  if (!card) return null
  const wide = view.mode === 'wide'
  const back = key === 'up' || key === 'left'
  if (wide && (key === 'left' || key === 'right')) {
    const x = clamp((card.x ?? 0) + (back ? -1 : 1), 0, GRID_WIDTH - card.cols)
    if (x === (card.x ?? 0)) return null
    const order = sorted.map((c) => (c.id === id ? { ...c, x } : c))
    return { x, order: settledOrder(order, heights, view) }
  }
  const inWay = (c: DashboardPlacement) => !wide || overlaps(rects.get(c.id)!, rects.get(id)!)
  const to = back ? sorted.slice(0, from).map(inWay).lastIndexOf(true) : sorted.findIndex((c, i) => i > from && inWay(c))
  if (to < 0) return null
  sorted.splice(from, 1)
  sorted.splice(to, 0, card)
  return { x: card.x ?? 0, order: wide ? settledOrder(sorted, heights, view) : sorted.map((c) => c.id) }
}

// ---- Reading a stored board

const rowsOf = (c: { h?: number }) => c.h || DEFAULT_CARD_HEIGHT

/** The column where a card this wide sits highest (the leftmost of equals) under the cards already there. Heights count in rows, as stored. */
function highestColumn(cards: readonly DashboardPlacement[], cols: number): number {
  const sky = new Array<number>(GRID_WIDTH).fill(0)
  for (const c of cards) {
    const x = c.x ?? 0
    sky.fill(Math.max(...sky.slice(x, x + c.cols)) + rowsOf(c), x, x + c.cols)
  }
  let best = 0
  let top = Infinity
  for (let x = 0; x + cols <= GRID_WIDTH; x++) {
    const here = Math.max(...sky.slice(x, x + cols))
    if (here < top) [best, top] = [x, here]
  }
  return best
}

/** A card with nothing but what a grid board stores. `rows` stays at 1 for a version that does not know the grid. */
function onGrid(c: DashboardPlacement, section: string, x: number, cols: number, h = c.h): DashboardPlacement {
  return { id: c.id, cols, rows: 1, section, x, ...(h ? { h } : {}), ...(c.narrow ? { narrow: c.narrow } : {}), ...(c.canvas ? { canvas: c.canvas } : {}) }
}

const gridSection = (id: string, name = ''): DashboardSection => ({ id, name, columns: [GRID_WIDTH] })
const widthOf = (c: DashboardPlacement) => clamp(Math.trunc(c.cols) || GRID_WIDTH, MIN_CARD_WIDTH, GRID_WIDTH)
// Before the grid a card was compact (a capped body), normal, tall or extra tall; the last two were only a least height, so they fit their content now.
const legacyHeight = (c: DashboardPlacement) => (c.rows < 0 ? COMPACT_HEIGHT : undefined)

/** Packs cards one by one, each where it sits highest. */
function pack(cards: readonly DashboardPlacement[], section: string, start: readonly DashboardPlacement[] = [], height: (c: DashboardPlacement) => number | undefined = (c) => c.h): DashboardPlacement[] {
  const placed = [...start]
  return cards.map((c) => {
    const cols = widthOf(c)
    const card = onGrid(c, section, highestColumn(placed, cols), cols, height(c))
    placed.push(card)
    return card
  })
}

/** A section of columns as grid cards: each column becomes a place and a width, read row by row. */
function fromColumns(cards: readonly DashboardPlacement[], section: DashboardSection, into: string): DashboardPlacement[] {
  const tops = section.columns.map(() => 0)
  const last = section.columns.length - 1
  return bySection(cards, section.id)
    .map((c) => {
      const column = clamp(Math.trunc(c.column ?? 0) || 0, 0, last)
      const top = tops[column]!
      const h = legacyHeight(c)
      tops[column] = top + rowsOf({ h })
      const x = section.columns.slice(0, column).reduce((a, b) => a + b, 0)
      return { top, card: onGrid(c, into, x, section.columns[column]!, h) }
    })
    .sort((a, b) => a.top - b.top || a.card.x! - b.card.x!)
    .map((p) => p.card)
}

/** A board of sections of columns (ADR-0144) as a grid: a titled section, with the untitled ones under it, is one tab. */
function convertSections(board: DashboardBoard): DashboardBoard {
  const old = board.sections!
  const sections: DashboardSection[] = []
  const cards: DashboardPlacement[] = []
  for (const s of old) {
    if (s.name || !sections.length) sections.push(gridSection(s.id, s.name))
    cards.push(...fromColumns(board.cards, s, sections[sections.length - 1]!.id))
  }
  const known = new Set(old.map((s) => s.id))
  const lost = board.cards.filter((c) => !c.section || !known.has(c.section))
  const first = sections[0]!.id
  return { ...board, grid: true, sections, cards: [...cards, ...pack(lost, first, bySection(cards, first), legacyHeight)] }
}

/**
 * The board as a grid with every card in a real place; a board that already is one is returned as it is. A board saved before the grid keeps its look: its
 * columns become places and widths. A card with no section (just added, or written by something that does not know the tabs) goes where it sits highest in
 * `into`, else in the first tab.
 */
export function settleBoard(board: DashboardBoard, into?: string): DashboardBoard {
  if (!board.grid) {
    if (board.sections?.length) return convertSections(board)
    return { ...board, grid: true, sections: [gridSection(MAIN_SECTION_ID)], cards: pack(board.cards, MAIN_SECTION_ID, [], legacyHeight) }
  }
  const sections = board.sections?.length ? board.sections : [gridSection(MAIN_SECTION_ID)]
  const known = new Set(sections.map((s) => s.id))
  const fits = (c: DashboardPlacement) => !!c.section && known.has(c.section) && c.cols >= MIN_CARD_WIDTH && (c.x ?? 0) >= 0 && (c.x ?? 0) + c.cols <= GRID_WIDTH
  if (sections === board.sections && board.cards.every(fits)) return board
  const home = into && known.has(into) ? into : sections[0]!.id
  const placed = board.cards.filter(fits)
  const cards = board.cards.map((c) => {
    if (fits(c)) return c
    const [card] = pack([c], home, bySection(placed, home))
    placed.push(card!)
    return card!
  })
  return { ...board, sections, cards }
}

/** The tabs of a board with their cards, in order. */
export function sectionsOf(board: DashboardBoard): { section: DashboardSection; cards: DashboardPlacement[] }[] {
  const settled = settleBoard(board)
  return settled.sections!.map((section) => ({ section, cards: bySection(settled.cards, section.id) }))
}

export const sectionName = (section: DashboardSection, index: number): string => section.name || UNNAMED_TAB(index)

// ---- Editing a board

const editCard = (board: DashboardBoard, id: string, edit: (c: DashboardPlacement) => DashboardPlacement): DashboardBoard => {
  const settled = settleBoard(board)
  const card = settled.cards.find((c) => c.id === id)
  const next = card && edit(card)
  return !next || next === card ? board : { ...settled, cards: settled.cards.map((c) => (c === card ? next : c)) }
}

/** Puts a card in a tab at column `x`. `order` is the order of that tab's cards afterwards; a card it does not name (one of a stack that is off) keeps its place in the list. */
export function placeCard(board: DashboardBoard, id: string, section: string, spot: CardSpotOnGrid): DashboardBoard {
  const settled = settleBoard(board)
  const card = settled.cards.find((c) => c.id === id)
  if (!card || !settled.sections!.some((s) => s.id === section)) return board
  const moved = { ...card, section, x: clamp(spot.x, 0, GRID_WIDTH - card.cols) }
  const list = card.section === section ? settled.cards.map((c) => (c === card ? moved : c)) : [...settled.cards.filter((c) => c !== card), moved]
  const inTab = new Map(bySection(list, section).map((c) => [c.id, c]))
  const order = spot.order.filter((x) => inTab.has(x))
  const named = new Set(order)
  let next = 0
  const cards = list.map((c) => (named.has(c.id) ? inTab.get(order[next++]!)! : c))
  const same = cards.every((c, i) => c.id === settled.cards[i]?.id) && card.section === section && (card.x ?? 0) === moved.x
  return same ? board : { ...settled, cards }
}

/** Moves a card to another tab, where it sits highest. */
export function moveToSection(board: DashboardBoard, id: string, section: string): DashboardBoard {
  const settled = settleBoard(board)
  const card = settled.cards.find((c) => c.id === id)
  if (!card || card.section === section || !settled.sections!.some((s) => s.id === section)) return board
  const rest = settled.cards.filter((c) => c !== card)
  return { ...settled, cards: [...rest, { ...card, section, x: highestColumn(bySection(rest, section), card.cols) }] }
}

/** Sets a card's width, height or both (`h` null fits it to its content). A card made wider than the room to its right moves left. */
export function sizeCard(board: DashboardBoard, id: string, size: { cols?: number; h?: number | null }): DashboardBoard {
  return editCard(board, id, (c) => {
    const cols = clamp(Math.round(size.cols ?? c.cols), MIN_CARD_WIDTH, GRID_WIDTH)
    const h = size.h === undefined ? c.h : size.h === null ? undefined : clamp(Math.round(size.h), MIN_CARD_HEIGHT, MAX_CARD_HEIGHT)
    const x = Math.min(c.x ?? 0, GRID_WIDTH - cols)
    if (cols === c.cols && (h ?? 0) === (c.h ?? 0)) return c
    return onGrid(c, c.section!, x, cols, h ?? 0)
  })
}

/** The width one step smaller or larger than this one, or null at the end of the steps. */
export const nextWidth = (cols: number, delta: -1 | 1): number | null =>
  (delta > 0 ? CARD_WIDTHS.find((w) => w > cols) : [...CARD_WIDTHS].reverse().find((w) => w < cols)) ?? null

/** Makes a card one step smaller or larger. One with a height of its own keeps its shape; one that fits its content finds its height again. */
export function scaleCard(board: DashboardBoard, id: string, delta: -1 | 1): DashboardBoard {
  const card = settleBoard(board).cards.find((c) => c.id === id)
  const cols = card && nextWidth(card.cols, delta)
  return cols ? sizeCard(board, id, { cols, ...(card.h ? { h: (card.h * cols) / card.cols } : {}) }) : board
}

/** How wide a card is on a phone or tablet. */
export const setNarrow = (board: DashboardBoard, id: string, narrow: 'half' | 'full'): DashboardBoard => editCard(board, id, (c) => (c.narrow === narrow ? c : { ...c, narrow }))

// ---- Tabs

/** The id the next tab gets. */
export function freshSectionId(board: DashboardBoard): string {
  const taken = new Set(settleBoard(board).sections!.map((s) => s.id))
  let n = taken.size + 1
  while (taken.has(`section-${n}`)) n++
  return `section-${n}`
}

/** Adds an empty tab at the end, up to the limit. */
export function addSection(board: DashboardBoard): DashboardBoard {
  const settled = settleBoard(board)
  return settled.sections!.length >= MAX_SECTIONS ? board : { ...settled, sections: [...settled.sections!, gridSection(freshSectionId(settled))] }
}

/** A name may be empty (the tab then shows its number) but not longer than a board's. */
export function renameSection(board: DashboardBoard, id: string, name: string): DashboardBoard {
  const settled = settleBoard(board)
  const trimmed = name.trim()
  const section = settled.sections!.find((s) => s.id === id)
  if (!section || section.name === trimmed || trimmed.length > MAX_BOARD_NAME) return board
  return { ...settled, sections: settled.sections!.map((s) => (s === section ? { ...s, name: trimmed } : s)) }
}

/** Removes a tab; its cards go under the cards of the tab before it (or after it, for the first), at their own columns and sizes. The only tab stays. */
export function removeSection(board: DashboardBoard, id: string): DashboardBoard {
  const settled = settleBoard(board)
  const sections = settled.sections!
  const at = sections.findIndex((s) => s.id === id)
  if (at < 0 || sections.length < 2) return board
  const heir = sections[at > 0 ? at - 1 : 1]!.id
  const cards = [...settled.cards.filter((c) => c.section !== id), ...bySection(settled.cards, id).map((c) => ({ ...c, section: heir }))]
  return { ...settled, sections: sections.filter((s) => s.id !== id), cards }
}

export function moveSection(board: DashboardBoard, id: string, delta: -1 | 1): DashboardBoard {
  const settled = settleBoard(board)
  const sections = [...settled.sections!]
  const from = sections.findIndex((s) => s.id === id)
  const to = from + delta
  if (from < 0 || to < 0 || to >= sections.length) return board
  ;[sections[from], sections[to]] = [sections[to]!, sections[from]!]
  return { ...settled, sections }
}

// ---- Arranging a tab, or the whole board, at once

/** Widths a row can have: each at least the narrowest card, adding to the grid. */
export const validWidths = (widths: readonly number[]): boolean => widths.length > 0 && widths.every((w) => Number.isInteger(w) && w >= MIN_CARD_WIDTH) && widths.reduce((a, b) => a + b, 0) === GRID_WIDTH

/** Deals cards into rows of widths: every row but the last takes one card per column, and the last takes the rest, each in its shortest column so far. */
function deal(cards: readonly DashboardPlacement[], rows: readonly (readonly number[])[]): DashboardPlacement[] {
  const last = rows[rows.length - 1]!
  const starts = rows.slice(0, -1).flat().length
  const heads = rows.slice(0, -1).flatMap((row) => row.map((w, i) => ({ w, x: row.slice(0, i).reduce((a, b) => a + b, 0) })))
  const loads = last.map(() => 0)
  return cards.map((c, i) => {
    if (i < starts) return onGrid(c, c.section!, heads[i]!.x, heads[i]!.w)
    const column = loads.indexOf(Math.min(...loads))
    loads[column]! += rowsOf(c)
    return onGrid(c, c.section!, last.slice(0, column).reduce((a, b) => a + b, 0), last[column]!)
  })
}

function rearrange(board: DashboardBoard, only: string | null, edit: (cards: DashboardPlacement[], section: string) => DashboardPlacement[]): DashboardBoard {
  const settled = settleBoard(board)
  const cards = settled.sections!.flatMap((s) => (only && s.id !== only ? bySection(settled.cards, s.id) : edit(bySection(settled.cards, s.id), s.id)))
  return { ...settled, cards }
}

/** Arranges a tab (or every tab) in rows of widths. The cards keep their order and heights. */
export const arrangeBoard = (board: DashboardBoard, rows: readonly (readonly number[])[], only: string | null = null): DashboardBoard =>
  rows.length && rows.every(validWidths) ? rearrange(board, only, (cards) => deal(cards, rows)) : board

/** Closes the holes of a tab (or every tab): each card keeps its size and its order and moves to where it sits highest. */
export const tidyBoard = (board: DashboardBoard, only: string | null = null): DashboardBoard => rearrange(board, only, (cards, section) => pack(cards, section))

/** What the screen shows of a tab's (or every tab's) places and widths, to tell whether two boards look arranged alike. */
export const shapeOf = (board: DashboardBoard, only: string | null = null): string =>
  JSON.stringify(sectionsOf(board).filter((s) => !only || s.section.id === only).map((s) => s.cards.map((c) => [c.id, c.x ?? 0, c.cols])))
