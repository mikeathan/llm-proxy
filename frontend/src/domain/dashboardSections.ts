import { COLUMN_CHOICES, GRID_WIDTH, MAIN_SECTION_ID, MAX_BOARD_NAME, MAX_COLUMNS, MAX_SECTIONS, MIN_COLUMN_WIDTH, SECTION_FALLBACK_NAME } from '../constants/dashboard'
import type { DashboardBoard, DashboardColumnChoice, DashboardDestination, DashboardPlacement, DashboardSection, DashboardSectionView } from '../types/dashboard'

// A board is sections of columns of cards (plan dashboard-cards-redesign, P4). The cards stay one flat list; a card's section and column say where it sits and
// its place in the list is its place in its column. These are pure functions over one board: each returns a new board, or the same one when nothing changes.

/**
 * How a board saved without sections reads: the old grid's own intent. A full-width card (12 of 12: a radar, a host card) is a section of its own, one column;
 * a run of narrower cards is one section of two columns, dealt out in their saved order (one card alone is one column). The sections are untitled. Past the
 * limit of sections the rest join the last one.
 */
function deriveSections(cards: DashboardPlacement[]): { sections: DashboardSection[]; places: Map<string, { section: string; column: number }> } {
  const groups: DashboardPlacement[][] = []
  let open = false
  for (const c of cards) {
    const full = c.cols >= GRID_WIDTH
    if (full && groups.length < MAX_SECTIONS) {
      groups.push([c])
      open = false
    } else if (open || groups.length >= MAX_SECTIONS) groups[groups.length - 1]!.push(c)
    else {
      groups.push([c])
      open = true
    }
  }
  if (!groups.length) groups.push([])
  const places = new Map<string, { section: string; column: number }>()
  const sections = groups.map((group, i): DashboardSection => {
    const id = i === 0 ? MAIN_SECTION_ID : `section-${i + 1}`
    const columns = group.length < 2 ? [GRID_WIDTH] : [GRID_WIDTH / 2, GRID_WIDTH / 2]
    group.forEach((c, n) => places.set(c.id, { section: id, column: n % columns.length }))
    return { id, name: '', columns }
  })
  return { sections, places }
}

/**
 * The board with every card in a real place. A board with no sections gets the ones `deriveSections` reads from it; a card with no place goes to the
 * shortest column of the first section; a card whose section is gone goes to the first section, and one past the last column to the last. Reading never
 * changes the board it was given: the first edit saves what this returns.
 */
export function settleBoard(board: DashboardBoard): DashboardBoard {
  if (!board.sections?.length) {
    const { sections, places } = deriveSections(board.cards)
    return { ...board, sections, cards: board.cards.map((c) => ({ ...c, ...places.get(c.id) })) }
  }
  const sections = board.sections.map((s) => ({ ...s, columns: [...s.columns] }))
  const byId = new Map(sections.map((s) => [s.id, s]))
  const counts = new Map(sections.map((s) => [s.id, s.columns.map(() => 0)]))
  const placed = board.cards.map((c): DashboardPlacement => {
    if (c.section === undefined) return { ...c }
    const section = byId.get(c.section) ?? sections[0]!
    const column = Math.min(Math.max(Math.trunc(c.column ?? 0) || 0, 0), section.columns.length - 1)
    counts.get(section.id)![column]!++
    return { ...c, section: section.id, column }
  })
  const first = sections[0]!
  const loads = counts.get(first.id)!
  for (const c of placed) {
    if (c.section !== undefined) continue
    const column = loads.indexOf(Math.min(...loads))
    loads[column]!++
    c.section = first.id
    c.column = column
  }
  return { ...board, sections, cards: placed }
}

/** The board as the screen draws it: each section with its columns and the cards in each, in order. */
export function sectionViews(board: DashboardBoard): DashboardSectionView[] {
  const settled = settleBoard(board)
  return settled.sections!.map((section) => ({
    section,
    columns: section.columns.map((width, column) => ({
      width,
      cards: settled.cards.map((placement, index) => ({ placement, index })).filter((c) => c.placement.section === section.id && c.placement.column === column),
    })),
  }))
}

/** Where a card can be moved to, by the section's name and its column ("Garden · column 2"). */
export function destinationsOf(board: DashboardBoard): DashboardDestination[] {
  return settleBoard(board).sections!.flatMap((s, i) =>
    s.columns.map((_, column) => ({ section: s.id, column, label: `${s.name || SECTION_FALLBACK_NAME(i + 1)}${s.columns.length > 1 ? ` · column ${column + 1}` : ''}` })),
  )
}

const sameColumn = (c: DashboardPlacement, section: string, column: number) => c.section === section && c.column === column

/**
 * Puts a card in a column: before `beforeId` when that card is in the column, else at its end. A card, section or column that is not there changes nothing.
 */
export function moveCardTo(board: DashboardBoard, cardId: string, sectionId: string, column: number, beforeId: string | null): DashboardBoard {
  const settled = settleBoard(board)
  const target = settled.sections!.find((s) => s.id === sectionId)
  const moved = settled.cards.find((c) => c.id === cardId)
  if (!moved || !target || !Number.isInteger(column) || column < 0 || column >= target.columns.length) return board
  const rest = settled.cards.filter((c) => c.id !== cardId)
  const before = beforeId && beforeId !== cardId ? rest.findIndex((c) => c.id === beforeId && sameColumn(c, sectionId, column)) : -1
  let at = before
  if (at < 0) {
    const last = rest.map((c, i) => (sameColumn(c, sectionId, column) ? i : -1)).filter((i) => i >= 0).pop()
    at = last === undefined ? rest.length : last + 1
  }
  rest.splice(at, 0, { ...moved, section: sectionId, column })
  return { ...settled, cards: rest }
}

/** Earlier or later inside the card's own column; at the end of the column it changes nothing. */
export function moveWithin(board: DashboardBoard, cardId: string, delta: -1 | 1): DashboardBoard {
  const settled = settleBoard(board)
  const card = settled.cards.find((c) => c.id === cardId)
  if (!card) return board
  const column = settled.cards.filter((c) => sameColumn(c, card.section!, card.column!))
  const from = column.findIndex((c) => c.id === cardId)
  const to = from + delta
  if (to < 0 || to >= column.length) return board
  return moveCardTo(settled, cardId, card.section!, card.column!, delta < 0 ? column[to]!.id : (column[to + 1]?.id ?? null))
}

const trimName = (name: string) => name.trim()

/** Adds an empty section of two equal columns at the end, up to the limit. */
export function addSection(board: DashboardBoard): DashboardBoard {
  const settled = settleBoard(board)
  const sections = settled.sections!
  if (sections.length >= MAX_SECTIONS) return settled
  const taken = new Set(sections.map((s) => s.id))
  let n = sections.length + 1
  while (taken.has(`section-${n}`)) n++
  return { ...settled, sections: [...sections, { id: `section-${n}`, name: '', columns: [GRID_WIDTH / 2, GRID_WIDTH / 2] }] }
}

/** A name may be empty (an untitled section) but not longer than a board's. */
export function renameSection(board: DashboardBoard, sectionId: string, name: string): DashboardBoard {
  const trimmed = trimName(name)
  const settled = settleBoard(board)
  if (trimmed.length > MAX_BOARD_NAME || !settled.sections!.some((s) => s.id === sectionId)) return board
  return { ...settled, sections: settled.sections!.map((s) => (s.id === sectionId ? { ...s, name: trimmed } : s)) }
}

/** Removes a section; its cards go to the last column of the section before it (or after it, for the first). The only section stays. */
export function removeSection(board: DashboardBoard, sectionId: string): DashboardBoard {
  const settled = settleBoard(board)
  const sections = settled.sections!
  const at = sections.findIndex((s) => s.id === sectionId)
  if (at < 0 || sections.length < 2) return board
  const heir = sections[at > 0 ? at - 1 : 1]!
  return {
    ...settled,
    sections: sections.filter((s) => s.id !== sectionId),
    cards: settled.cards.map((c) => (c.section === sectionId ? { ...c, section: heir.id, column: heir.columns.length - 1 } : c)),
  }
}

export function moveSection(board: DashboardBoard, sectionId: string, delta: -1 | 1): DashboardBoard {
  const settled = settleBoard(board)
  const sections = [...settled.sections!]
  const from = sections.findIndex((s) => s.id === sectionId)
  const to = from + delta
  if (from < 0 || to < 0 || to >= sections.length) return board
  ;[sections[from], sections[to]] = [sections[to]!, sections[from]!]
  return { ...settled, sections }
}

/** Widths a section can have: 1 to 4 columns, none under the minimum, adding to the grid. */
export const validWidths = (widths: readonly number[]): boolean =>
  widths.length >= 1 && widths.length <= MAX_COLUMNS && widths.every((w) => Number.isInteger(w) && w >= MIN_COLUMN_WIDTH) && widths.reduce((a, b) => a + b, 0) === GRID_WIDTH

function withColumns(section: DashboardSection, widths: number[]): DashboardSection {
  return { ...section, columns: [...widths] }
}

/** How much of a column a card takes, for dealing: its rows, and half a row for Compact (stored as -1). */
const heightOf = (c: DashboardPlacement): number => (c.rows > 0 ? c.rows : 0.5)

/**
 * A settled section's cards in the order they are read on screen: by where each starts from the top of its column (the heights above it), then left to
 * right. Dealing cards in this order gives them back the same columns, so arranging twice changes nothing.
 */
function readingOrder(cards: readonly DashboardPlacement[], section: DashboardSection): DashboardPlacement[] {
  const tops = section.columns.map(() => 0)
  const placed = cards
    .filter((c) => c.section === section.id)
    .map((c) => {
      const top = tops[c.column!]!
      tops[c.column!] = top + heightOf(c)
      return { c, top }
    })
  return placed.sort((a, b) => a.top - b.top || a.c.column! - b.c.column!).map((p) => p.c)
}

/** Deals cards into a section's columns, in order, each into the shortest column so far (the leftmost of equals), so the columns end as even as they can. */
function deal(cards: readonly DashboardPlacement[], section: DashboardSection): DashboardPlacement[] {
  const loads = section.columns.map(() => 0)
  return cards.map((c) => {
    const column = loads.indexOf(Math.min(...loads))
    loads[column]! += heightOf(c)
    return { ...c, section: section.id, column }
  })
}

/**
 * Changes a section's columns. A new number of columns deals the section's cards out again in reading order, so going from one column to two spreads them
 * instead of leaving the second empty; new widths alone move nothing. Widths that cannot be drawn change nothing.
 */
export function setColumns(board: DashboardBoard, sectionId: string, widths: readonly number[]): DashboardBoard {
  const settled = settleBoard(board)
  const section = settled.sections!.find((s) => s.id === sectionId)
  if (!validWidths(widths) || !section) return board
  const next = withColumns(section, [...widths])
  const sections = settled.sections!.map((s) => (s.id === sectionId ? next : s))
  if (widths.length === section.columns.length) return { ...settled, sections }
  const dealt = new Map(deal(readingOrder(settled.cards, section), next).map((c) => [c.id, c]))
  return { ...settled, sections, cards: settled.cards.map((c) => dealt.get(c.id) ?? c) }
}

/**
 * The groups the edit bar arranges: a titled section with the untitled ones under it. Untitled sections before the first titled one are a group of their
 * own. A board saved before sections reads as one untitled section per wide card, so they all join into one instead of each being split in columns.
 */
function groupsOf(sections: readonly DashboardSection[]): DashboardSection[][] {
  const groups: DashboardSection[][] = []
  for (const s of sections) {
    if (s.name || !groups.length) groups.push([s])
    else groups[groups.length - 1]!.push(s)
  }
  return groups
}

/** A fresh section id: the group's own ids first (so arranging again keeps them), then the next unused `section-n`. */
function idMaker(group: readonly DashboardSection[], taken: Set<string>): () => string {
  const own = group.map((s) => s.id)
  let n = 1
  return () => {
    const id = own.shift() ?? (() => {
      while (taken.has(`section-${n}`)) n++
      return `section-${n}`
    })()
    taken.add(id)
    return id
  }
}

/**
 * Lays one group's cards out in rows of sections: every row but the last takes one card per column, the last row is dealt the rest. A row is made
 * only while cards are left (a group always keeps one), and never more than `room` sections; the last one made takes whatever is left.
 */
function arrangeGroup(group: readonly DashboardSection[], cards: readonly DashboardPlacement[], rows: readonly (readonly number[])[], room: number, nextId: () => string) {
  const order = group.flatMap((s) => readingOrder(cards, s))
  const sections: DashboardSection[] = []
  const placed: DashboardPlacement[] = []
  let at = 0
  for (let r = 0; r < rows.length && sections.length < room && (r === 0 || at < order.length); r++) {
    const last = r === rows.length - 1 || sections.length === room - 1
    const section: DashboardSection = { id: nextId(), name: r === 0 ? group[0]!.name : '', columns: [...rows[r]!] }
    const take = last ? order.length - at : Math.min(rows[r]!.length, order.length - at)
    placed.push(...deal(order.slice(at, at + take), section))
    at += take
    sections.push(section)
  }
  return { sections, placed }
}

/**
 * Arranges a whole board in one choice of the edit bar (rows of column widths). Each group keeps its title and the cards keep their order and heights;
 * the cards are dealt so the columns come out even. Rows that cannot be drawn change nothing.
 */
export function arrangeBoard(board: DashboardBoard, rows: readonly (readonly number[])[]): DashboardBoard {
  if (!rows.length || !rows.every(validWidths)) return board
  const settled = settleBoard(board)
  const groups = groupsOf(settled.sections!)
  const taken = new Set(settled.sections!.map((s) => s.id))
  const sections: DashboardSection[] = []
  const cards: DashboardPlacement[] = []
  groups.forEach((group, i) => {
    group.forEach((s) => taken.delete(s.id))
    const room = MAX_SECTIONS - sections.length - (groups.length - i - 1)
    const out = arrangeGroup(group, settled.cards, rows, room, idMaker(group, taken))
    sections.push(...out.sections)
    cards.push(...out.placed)
  })
  return { ...settled, sections, cards }
}

/** The widths after moving the divider after column `index` by `delta` grid columns, neither side going under the minimum. */
export function resizeDivider(widths: readonly number[], index: number, delta: number): number[] {
  const left = widths[index]
  const right = widths[index + 1]
  if (left === undefined || right === undefined) return [...widths]
  const move = Math.min(Math.max(delta, MIN_COLUMN_WIDTH - left), right - MIN_COLUMN_WIDTH)
  return widths.map((w, i) => (i === index ? w + move : i === index + 1 ? w - move : w))
}

/** The choices of columns a section offers: one column, two equal, one to two, two to one, three, four. */
export const columnChoices = (): readonly DashboardColumnChoice[] => COLUMN_CHOICES

/** The choice that is these widths, or undefined once a divider has been dragged to something else. */
export const choiceOf = (widths: readonly number[]): DashboardColumnChoice | undefined => COLUMN_CHOICES.find((c) => c.widths.length === widths.length && c.widths.every((w, i) => w === widths[i]))
