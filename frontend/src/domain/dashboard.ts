import { BOARD_TEMPLATES, GROUP_LABELS, HOME_BOARD_ID, INTRODUCED_BOARDS, LARGE_CARD_FROM_PX, SMALL_CARD_BELOW_PX, MAX_BOARDS, MAX_BOARD_NAME, MAX_CARDS_PER_BOARD, NEW_BOARD_NAME, PINNED_COLS, ARRANGEMENTS } from '../constants/dashboard'
import { STACK_IDS } from '../types/stacks'
import { isPanelCard, panelCardId } from './panels'
import { isCanvasCard } from './canvas'
import { arrangeBoard, settleBoard, shapeOf } from './dashboardGrid'
import type { CardSpot, DraftedSection, DashboardBoard, DashboardBoardTemplate, DashboardBoardView, DashboardCardDef, DashboardArrangement, DashboardCardSize, DashboardCols, DashboardGroup, DashboardLayout, DashboardPlacement, DashboardSpacing, DashboardSource, DashboardTab } from '../types/dashboard'

// The dashboard's layout rules, as pure functions: each takes a layout (or a board's cards) and returns a new one, so the
// composable that owns the state stays thin and every rule is testable without a screen.

/** The size a card has for its own width in pixels. Not yet measured (zero or not a number) counts as large, so nothing is hidden before layout. */
export function sizeForWidth(px: number): DashboardCardSize {
  if (!Number.isFinite(px) || px <= 0) return 'lg'
  if (px < SMALL_CARD_BELOW_PX) return 'xs'
  return px < LARGE_CARD_FROM_PX ? 'sm' : 'lg'
}

const clone = (cards: readonly DashboardPlacement[]): DashboardPlacement[] => cards.map((c) => ({ ...c }))

const boardFromTemplate = (t: DashboardBoardTemplate): DashboardBoard => ({ id: t.id, name: t.name, cards: clone(t.cards) })

export const templateOf = (boardId: string): DashboardBoardTemplate | undefined => BOARD_TEMPLATES.find((t) => t.id === boardId)

/** The view a shipped board shows in place of cards, if it is one (ADR-0089). */
export const viewOf = (boardId: string): DashboardBoardView | undefined => templateOf(boardId)?.view

/** The group a shipped board belongs to (its tab in the strip), if any. */
export const groupOf = (boardId: string): DashboardGroup | undefined => templateOf(boardId)?.group

/** The boards a person starts with: Home and every board a stack ships. */
export function shippedLayout(): DashboardLayout {
  return { boards: BOARD_TEMPLATES.filter((t) => t.id === HOME_BOARD_ID || t.source !== null).map(boardFromTemplate) }
}

/**
 * What the screen shows for a stored layout. Nothing stored means the shipped boards. A card the screen has no definition for
 * (a stack removed since) is dropped; Home is always there, because it is the page people land on.
 */
export function reconcile(stored: DashboardLayout, knownCards: ReadonlySet<string>): DashboardLayout {
  if (!stored.boards.length) return pruned(shippedLayout(), knownCards)
  const boards = pruned(stored, knownCards).boards
  if (boards.some((b) => b.id === HOME_BOARD_ID)) return { boards }
  const home = templateOf(HOME_BOARD_ID)
  return { boards: [...(home ? [boardFromTemplate(home)] : []), ...boards] }
}

/**
 * Gives a layout the shipped boards that are newer than it, each once. `introduced` names those it was given before, so one the owner removed stays away;
 * a layout with no room for one is offered it again when there is. The answer names what it has been given by now, to be saved with the next edit.
 */
export function introduce(layout: DashboardLayout, introduced: readonly string[]): { layout: DashboardLayout; introduced: string[] } {
  const given = [...introduced]
  let boards = layout.boards
  for (const id of INTRODUCED_BOARDS) {
    const template = templateOf(id)
    if (given.includes(id) || !template) continue
    if (!boards.some((b) => b.id === id)) {
      if (boards.length >= MAX_BOARDS) continue
      boards = [...boards, boardFromTemplate(template)]
    }
    given.push(id)
  }
  return { layout: { boards }, introduced: given }
}

function pruned(layout: DashboardLayout, known: ReadonlySet<string>): DashboardLayout {
  // A board that shows a view has no cards (ADR-0089); a layout saved before that may still list some, which would only confuse the rest of the screen.
  return { boards: layout.boards.map((b) => ({ ...b, cards: viewOf(b.id) ? [] : b.cards.filter((c) => known.has(c.id) || isPanelCard(c.id) || (isCanvasCard(c.id) && !!c.canvas)).map((c) => ({ ...c })) })) }
}

const replaceBoard = (layout: DashboardLayout, id: string, edit: (b: DashboardBoard) => DashboardBoard): DashboardLayout => ({
  boards: layout.boards.map((b) => (b.id === id ? edit(b) : b)),
})

const replaceCards = (layout: DashboardLayout, id: string, edit: (cards: DashboardPlacement[]) => DashboardPlacement[]): DashboardLayout =>
  replaceBoard(layout, id, (b) => ({ ...b, cards: edit(clone(b.cards)) }))

export function removeCard(layout: DashboardLayout, boardId: string, cardId: string): DashboardLayout {
  return replaceCards(layout, boardId, (cards) => cards.filter((c) => c.id !== cardId))
}

/** Takes a card off every board (a deleted panel's card). */
export function removeCardEverywhere(layout: DashboardLayout, cardId: string): DashboardLayout {
  return { boards: layout.boards.map((b) => ({ ...b, cards: b.cards.filter((c) => c.id !== cardId).map((c) => ({ ...c })) })) }
}

export function spotsOf(layout: DashboardLayout, cardId: string): CardSpot[] {
  return layout.boards.flatMap((b) => {
    const index = b.cards.findIndex((c) => c.id === cardId)
    return index < 0 ? [] : [{ boardId: b.id, index, card: { ...b.cards[index]! } }]
  })
}

/** Puts a card back where it was (its board and place, as far as the board still has room); a board that is gone, or already holding the card, is left alone. */
export function putBack(layout: DashboardLayout, spots: readonly CardSpot[]): DashboardLayout {
  return spots.reduce(
    (l, s) =>
      replaceBoard(l, s.boardId, (b) => {
        if (b.cards.length >= MAX_CARDS_PER_BOARD || b.cards.some((c) => c.id === s.card.id)) return b
        const cards = clone(b.cards)
        cards.splice(Math.min(s.index, cards.length), 0, { ...s.card })
        return { ...b, cards }
      }),
    layout,
  )
}

/** Adds a card where it sits highest on a tab (the first when none is named). A card already on the board, or a board at its limit, changes nothing. */
export function addCard(layout: DashboardLayout, boardId: string, card: DashboardPlacement, tab?: string): DashboardLayout {
  return editBoard(layout, boardId, (b) => {
    if (b.cards.length >= MAX_CARDS_PER_BOARD || b.cards.some((c) => c.id === card.id)) return b
    // A board still as it came, or saved before the grid, is only appended to: it is read as a grid either way.
    if (!b.sections?.length) return { ...b, cards: [...b.cards, { ...card }] }
    const grid = settleBoard(b)
    return settleBoard({ ...grid, cards: [...grid.cards, { ...card }] }, tab)
  })
}

/** Copies a card from a stack's board to Home at a small size, so a stack view feeds Home without being built twice. */
export function pinToHome(layout: DashboardLayout, cardId: string): DashboardLayout {
  return addCard(layout, HOME_BOARD_ID, { id: cardId, cols: PINNED_COLS, rows: 1 })
}

export const isOnBoard = (layout: DashboardLayout, boardId: string, cardId: string): boolean =>
  layout.boards.find((b) => b.id === boardId)?.cards.some((c) => c.id === cardId) ?? false

/** Puts one board back to how it shipped (its cards, order and sizes); a board that did not ship is left as it is. Its spacing is kept. */
export function resetToShipped(layout: DashboardLayout, boardId: string): DashboardLayout {
  const t = templateOf(boardId)
  // The shipped cards carry no places, so the board reads as sections again from them (sections are dropped here, not kept empty).
  return t ? replaceBoard(layout, boardId, ({ sections: _gone, grid: _too, ...b }) => ({ ...b, cards: clone(t.cards) })) : layout
}

/**
 * How a tab (or every tab) of a board is arranged: as shipped (never edited, the shipped cards), one of the edit bar's choices, or custom. It is in a choice
 * when arranging it that way again would change nothing it shows.
 */
export function arrangementOf(board: DashboardBoard, tab: string | null = null): DashboardArrangement['id'] | 'shipped' | 'custom' {
  if (!board.sections?.length) {
    const t = templateOf(board.id)
    const same = !!t && t.cards.length === board.cards.length && t.cards.every((c, i) => c.id === board.cards[i]!.id && c.cols === board.cards[i]!.cols && c.rows === board.cards[i]!.rows)
    if (same) return 'shipped'
  }
  const now = shapeOf(board, tab)
  return ARRANGEMENTS.find((a) => shapeOf(arrangeBoard(board, a.rows, tab), tab) === now)?.id ?? 'custom'
}

/** The room between one board's cards. Normal is stored as nothing, so a board saved before spacing existed reads the same. */
export function setSpacing(layout: DashboardLayout, boardId: string, spacing: DashboardSpacing): DashboardLayout {
  const b = layout.boards.find((x) => x.id === boardId)
  if (!b || (b.spacing ?? 'normal') === spacing) return layout
  return replaceBoard(layout, boardId, ({ spacing: _old, ...rest }) => (spacing === 'normal' ? rest : { ...rest, spacing }))
}

/** Applies a board edit (the pure functions of dashboardGrid). The layout is returned as it was when the edit changed nothing. */
export function editBoard(layout: DashboardLayout, boardId: string, edit: (b: DashboardBoard) => DashboardBoard): DashboardLayout {
  const current = layout.boards.find((b) => b.id === boardId)
  if (!current) return layout
  const next = edit(current)
  return next === current ? layout : replaceBoard(layout, boardId, () => next)
}

/**
 * Gives every card of a board with tabs a place (a card pinned or put back may arrive without one). A card on a board that has none carries none
 * (a card put back after its board went back to how it shipped still has the place it had).
 */
export const settleLayout = (layout: DashboardLayout): DashboardLayout => ({ boards: layout.boards.map(settledBoard) })

function settledBoard(b: DashboardBoard): DashboardBoard {
  if (b.sections?.length) return settleBoard(b)
  if (!b.cards.some((c) => c.section !== undefined || c.column !== undefined)) return b
  return { ...b, cards: b.cards.map(({ section: _s, column: _c, x: _x, h: _h, ...plain }) => plain) }
}

const slug = (name: string): string => name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, MAX_BOARD_NAME) || 'board'

function freshId(layout: DashboardLayout, base: string): string {
  const taken = new Set(layout.boards.map((b) => b.id))
  if (!taken.has(base)) return base
  for (let n = 2; ; n++) {
    const candidate = `${base.slice(0, MAX_BOARD_NAME - String(n).length - 1)}-${n}`
    if (!taken.has(candidate)) return candidate
  }
}

/** A blank board, or one of the shipped boards. Returns the layout and the id of the board added, or the layout unchanged at the limit. */
export function addBoard(layout: DashboardLayout, template?: DashboardBoardTemplate): { layout: DashboardLayout; id: string | null } {
  if (layout.boards.length >= MAX_BOARDS) return { layout, id: null }
  const board = template ? boardFromTemplate(template) : { id: freshId(layout, slug(NEW_BOARD_NAME)), name: NEW_BOARD_NAME, cards: [] }
  if (template) board.id = freshId(layout, template.id)
  return { layout: { boards: [...layout.boards, board] }, id: board.id }
}

/** A row of 1 to 3 panels as equal columns on the grid of twelve (ADR-0144; a column is at least 3 wide). */
const equalColumns = (n: number): DashboardCols[] => (n <= 1 ? [12] : n === 2 ? [6, 6] : [4, 4, 4])

/**
 * Adds a board the assistant drafted: one section for each row, each panel the card of one column. The panels are already saved; this only lays
 * them out. A name that is taken gets a free id, a long one is cut to what the server takes, and the layout is returned unchanged at the board limit.
 */
export function addDraftedBoard(layout: DashboardLayout, name: string, rows: readonly DraftedSection[]): { layout: DashboardLayout; id: string | null } {
  if (layout.boards.length >= MAX_BOARDS) return { layout, id: null }
  const title = name.trim().slice(0, MAX_BOARD_NAME) || NEW_BOARD_NAME
  const sections = rows.map((r, i) => ({ id: `s${i + 1}`, name: r.name.trim().slice(0, MAX_BOARD_NAME), columns: equalColumns(r.panelIds.length) }))
  const cards = rows.flatMap((r, i) => r.panelIds.map((id, column): DashboardPlacement => ({ id: panelCardId(id), cols: sections[i].columns[column] as DashboardCols, rows: 1, section: sections[i].id, column })))
  const board: DashboardBoard = { id: freshId(layout, slug(title)), name: title, cards, sections }
  return { layout: { boards: [...layout.boards, board] }, id: board.id }
}

/** Home cannot be removed: it is where the dashboard opens. */
export function removeBoard(layout: DashboardLayout, boardId: string): DashboardLayout {
  return boardId === HOME_BOARD_ID ? layout : { boards: layout.boards.filter((b) => b.id !== boardId) }
}

/** An empty or over-long name is refused (the layout is returned as it was). */
export function renameBoard(layout: DashboardLayout, boardId: string, name: string): DashboardLayout {
  const trimmed = name.trim()
  if (!trimmed || trimmed.length > MAX_BOARD_NAME) return layout
  return replaceBoard(layout, boardId, (b) => ({ ...b, name: trimmed }))
}

/**
 * Which stacks the cards of a board come from, for what the stacks' cards share above the board. A board that shows a view (the Newsroom's brief and feed) has
 * no cards: whatever an older saved layout still lists on it is not shown, so it shares nothing.
 */
export function stackSourcesOf(board: DashboardBoard, defs: ReadonlyMap<string, DashboardCardDef>): { network: boolean; radio: boolean } {
  if (viewOf(board.id)) return { network: false, radio: false }
  const sources = new Set(board.cards.map((c) => defs.get(c.id)?.source))
  return { network: sources.has('network'), radio: sources.has('radio') }
}

/** Whether anything on the board changes with Simple or Advanced, so the switch is worth showing: no card that does, no switch. */
export const boardHasDetail = (board: DashboardBoard, defs: ReadonlyMap<string, DashboardCardDef>): boolean =>
  !viewOf(board.id) && board.cards.some((c) => defs.get(c.id)?.detail === true)

const STACK_SOURCES: ReadonlySet<string> = new Set(STACK_IDS)

/**
 * Whether something that comes from `source` is worth offering. Host, assistant, automations and reminders are always there; a stack's
 * cards and board are offered only while the stack has a module on. `on` null means the list of stacks is not known: offer everything.
 */
export const sourceIsOn = (source: DashboardSource | null, on: ReadonlySet<string> | null): boolean =>
  on === null || source === null || !STACK_SOURCES.has(source) || on.has(source)

/**
 * What the screen shows of a stored layout while some stacks are off: a stack's board and its cards are hidden (not deleted, so they come back
 * with the stack). A board the owner made keeps its other cards. `on` null means unknown: show everything.
 */
export function visibleLayout(layout: DashboardLayout, defs: ReadonlyMap<string, DashboardCardDef>, on: ReadonlySet<string> | null): DashboardLayout {
  if (on === null) return layout
  const boards = layout.boards
    .filter((b) => sourceIsOn(templateOf(b.id)?.source ?? null, on))
    .map((b) => ({ ...b, cards: b.cards.filter((c) => sourceIsOn(defs.get(c.id)?.source ?? null, on)) }))
  return { boards }
}

/**
 * The cards a shipped board has now that the owner's saved copy of it does not, and that they have not been told about: a board saved before a card
 * existed would otherwise never show it. `seen` are the card ids already offered for this board.
 */
export function newShippedCards(board: DashboardBoard, seen: readonly string[], on: ReadonlySet<string> | null, defs: ReadonlyMap<string, DashboardCardDef>): string[] {
  const template = templateOf(board.id)
  if (!template) return []
  const have = new Set(board.cards.map((c) => c.id))
  return template.cards.map((c) => c.id).filter((id) => !have.has(id) && !seen.includes(id) && defs.has(id) && sourceIsOn(defs.get(id)!.source, on))
}

/** The cards the catalogue offers: those whose stack is on. */
export const cardsToOffer = (defs: readonly DashboardCardDef[], on: ReadonlySet<string> | null): DashboardCardDef[] => defs.filter((d) => sourceIsOn(d.source, on))

/**
 * The shipped boards that are not on the dashboard now and whose stack is on, for the "Add board" menu. A group is offered once (its first board,
 * which brings the tab and opens the rest as sub-tabs), and not at all while any board of it is on the layout: the sub-tabs offer the others.
 */
export function boardsToOffer(layout: DashboardLayout, on: ReadonlySet<string> | null = null): DashboardBoardTemplate[] {
  const present = new Set(layout.boards.map((b) => b.id))
  const grouped = (g: DashboardGroup) => BOARD_TEMPLATES.some((t) => t.group === g && present.has(t.id))
  const firstOf = new Set<DashboardGroup>()
  return BOARD_TEMPLATES.filter((t) => {
    if (t.source === null || present.has(t.id) || !sourceIsOn(t.source, on)) return false
    if (!t.group) return true
    if (grouped(t.group) || firstOf.has(t.group)) return false
    firstOf.add(t.group)
    return true
  })
}

/**
 * The tabs of the strip for the boards on the layout. A stack's boards share one tab with a row of sub-tabs: every board the stack ships is a
 * sub-tab, in the shipped order, whether or not the owner's layout has it yet (opening one that is missing adds it). A board of the owner's own is a
 * tab with its own name. The group's tab sits where its first board is, and opens the first of its boards the layout has.
 */
export function boardTabs(boards: readonly DashboardBoard[], on: ReadonlySet<string> | null): DashboardTab[] {
  const tabs: DashboardTab[] = []
  const have = new Set(boards.map((b) => b.id))
  const done = new Set<DashboardGroup>()
  for (const b of boards) {
    const group = templateOf(b.id)?.group
    if (!group) {
      tabs.push({ id: b.id, label: b.name, subTabs: [] })
      continue
    }
    if (done.has(group)) continue
    done.add(group)
    const members = BOARD_TEMPLATES.filter((t) => t.group === group && sourceIsOn(t.source, on))
    const first = members.find((t) => have.has(t.id))
    if (first) tabs.push({ id: first.id, label: GROUP_LABELS[group], group, subTabs: members.map((t) => ({ id: t.id, label: t.name, present: have.has(t.id) })) })
  }
  return tabs
}
