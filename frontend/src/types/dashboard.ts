import type { Component } from 'vue'
import type { CanvasKind } from './canvas'
import type { RouteLocationRaw } from 'vue-router'

// The dashboard: boards (tabs) of cards. The server keeps the layout (which card, in what order, how large); what a card shows
// is read by the card itself from its own stack. Cols is a width on a grid of twelve columns.

/** A width in grid columns, 2 to 12. */
export type DashboardCols = number
// A card's height step on a board saved before the grid (ADR-0169): 1 Normal, 2 Tall, 3 Extra tall, -1 Compact. Compact is not 0, so a missing value is never read as a height.
export type DashboardRows = -1 | 1 | 2 | 3

/** Where a card's facts come from; shown as the chip in its header and used to group the catalogue. */
export type DashboardSource = 'host' | 'assistant' | 'automations' | 'reminders' | 'network' | 'radio' | 'agents' | 'newsroom' | 'places' | 'lab'

/** One card on a board, as the server stores it. */
export interface DashboardPlacement {
  id: string
  cols: DashboardCols
  rows: DashboardRows
  /** The tab the card is on. `column` is its column on a board saved before the grid. */
  section?: string
  column?: number
  /** On a grid board: the column (from 0) it starts at, and its height in grid rows (none fits its content). */
  x?: number
  h?: number
  /** Its width on a phone or tablet; none follows `cols`. */
  narrow?: 'half' | 'full'
  /** Set on a pinned canvas card (an id starting "canvas-"): the workspace file it draws. */
  canvas?: DashboardCanvasRef
}

/** Where a pinned canvas lives: the card keeps this reference, never the picture, so rewriting the file updates the card. */
export interface DashboardCanvasRef {
  /** A drawn kind, or "image": a picture file the workspace already holds, shown as it is. */
  kind: CanvasKind | 'image'
  title: string
  workspace: string
  path: string
}

/** A tab of a board. The name may be empty. `columns` is one of twelve on a grid board; on a board saved before it, the widths of the section's columns. */
export interface DashboardSection {
  id: string
  name: string
  columns: number[]
}

export interface DashboardBoard {
  id: string
  name: string
  cards: DashboardPlacement[]
  /** Its tabs. A board saved without any reads as one. */
  sections?: DashboardSection[]
  /** True when each card has its own place and size (ADR-0169); a board without it is converted when it is read. */
  grid?: boolean
  /** The room between its cards; left out for normal. */
  spacing?: Exclude<DashboardSpacing, 'normal'>
}

/** One choice of columns for a section. */
export interface DashboardColumnChoice {
  id: string
  label: string
  widths: number[]
}

/**
 * One choice of the edit bar, for a whole board: rows of sections, each row the widths of its columns. One row is one choice of columns; more rows
 * are a layout such as two side by side above one wide.
 */
export interface DashboardArrangement {
  id: string
  label: string
  rows: number[][]
}

export interface DashboardLayout {
  boards: DashboardBoard[]
  /** The newer shipped boards this saved layout was given once: one that is named here and not on it was removed by the owner. */
  introduced?: string[]
}

/** What the card catalogue knows about a card: where it comes from, its title, its default size and where its arrow goes. */
/**
 * What a panel card may ask of the dashboard it is on: drop its card from every board (its panel was deleted; the answer puts the card back
 * where it was), and reload the panel list (its title or refresh changed).
 */
export interface DashboardPanelActions {
  removeEverywhere: (cardId: string) => () => void
  reloadPanels: () => Promise<void>
}

export interface DashboardCardDef {
  id: string
  source: DashboardSource
  title: string
  component: Component
  cols: DashboardCols
  rows: DashboardRows
  /** The control or settings page that acts on what the card shows; the card's arrow opens it. */
  control: () => RouteLocationRaw
  /** True when what the card shows changes with Simple or Advanced, so a board with such a card offers the switch; a card without it has nothing to switch. */
  detail?: boolean
}

/** A stack whose shipped boards are shown as one tab with a row of sub-tabs under it, not one tab each. */
export type DashboardGroup = 'network' | 'newsroom'

/** A shipped board that is one page to read rather than a grid of cards (ADR-0089): the Newsroom's brief and its feed, the map of what is around the owner, and the Lab. */
export type DashboardBoardView = 'newsroom-brief' | 'newsroom-feed' | 'places-map' | 'lab'

/** How a board view is drawn: its component, and whether it takes the whole width (a page to read) or the usual page width (lists). */
export interface DashboardBoardViewDef {
  component: Component
  wide: boolean
  /** On a phone the view has the whole screen under the top strip, which then holds the choice of board and Edit. */
  fillsPhone?: boolean
}

/** A board that ships ready-made: a name and the cards it starts with. */
export interface DashboardBoardTemplate {
  id: string
  name: string
  /** Boards that share a group are one tab in the strip; the board's name is then its sub-tab. */
  group?: DashboardGroup
  /** Boards a stack ships carry the stack's source, so the catalogue can say where they come from. */
  source: DashboardSource | null
  /** A board that shows one view in place of cards: it has no cards to add, move or reset, and its view fills the board. */
  view?: DashboardBoardView
  cards: readonly DashboardPlacement[]
}

/** One sub-tab of a group: a board the group ships, whether or not the owner's layout has it yet (opening it adds it). */
export interface DashboardSubTab {
  id: string
  label: string
  present: boolean
}

/** One tab of the strip: a single board, or a group of boards with its sub-tabs. `id` is the board that opens when the tab is chosen. */
export interface DashboardTab {
  id: string
  label: string
  group?: DashboardGroup
  subTabs: DashboardSubTab[]
}

/** How much room a card has, by its own width: small shows a headline, medium adds a trend or a short list, large shows the detail. */
export type DashboardCardSize = 'xs' | 'sm' | 'lg'

/** The lines on stack pages that point to the dashboard: a stack's board, or one card of it. */
export type BoardHintKey = 'network' | 'radio' | 'agents' | 'newsroom' | 'places' | 'models'

/** The layout choices that re-flow the cards of one board. */
/** The room between a board's cards; normal is stored as nothing. */
export type DashboardSpacing = 'tight' | 'normal' | 'roomy'

/** Where a card sits now, on every board that has it: the board, its place in the list and its size. */
export interface CardSpot {
  boardId: string
  index: number
  card: DashboardPlacement
}

/** The result of pinning a canvas card to Home: the new layout, or why it was refused. */
export type PinOutcome = { ok: true; layout: DashboardLayout } | { ok: false; reason: 'full' }

/** An arrow key on an edited card's grip (it moves the card) or on its corner (it sizes it). */
export type GridKey = 'up' | 'down' | 'left' | 'right'

/** How much room the board has: the grid of twelve, or two tracks on a tablet and on a phone. */
export type GridMode = 'wide' | 'medium' | 'phone'

export interface GridView {
  mode: GridMode
  /** The room between cards, in pixels. */
  gap: number
}

/** Where a card is drawn: `x` and `cols` in tracks (twelve, or two on a narrow screen), the rest in pixels. */
export interface CardRect {
  x: number
  cols: number
  top: number
  height: number
}

export interface GridLayout {
  rects: Map<string, CardRect>
  height: number
}

/** Where a moved card lands in a tab: its column, and the order of the tab's cards with it. */
export interface CardSpotOnGrid {
  x: number
  order: string[]
}

/** One row of a drafted board: its heading (may be empty) and the saved panels it holds, side by side. */
export interface DraftedSection {
  name: string
  panelIds: readonly string[]
}
