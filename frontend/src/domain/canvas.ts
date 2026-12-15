import { CANVAS_CARD_COLS, CANVAS_CARD_PREFIX, CANVAS_FILE_SUFFIX, CANVAS_LABELS, CANVAS_MAX_CARDS, CANVAS_PIN_FOLDER, CANVAS_TITLE_MAX } from '../constants/canvas'
import { HOME_BOARD_ID, MAX_CARDS_PER_BOARD } from '../constants/dashboard'
import type { CanvasKind } from '../types/canvas'
import type { DashboardCanvasRef, DashboardLayout, DashboardPlacement, PinOutcome } from '../types/dashboard'

/** A pinned canvas card's id is the prefix and a short lower-case key (the server keeps ids to lower-case letters, digits and hyphens). */
export const isCanvasCard = (cardId: string): boolean => cardId.startsWith(CANVAS_CARD_PREFIX) && cardId.length > CANVAS_CARD_PREFIX.length

export const canvasCardId = (key: string): string => CANVAS_CARD_PREFIX + key

/** The workspace file a pin writes: folder, the card's key and the suffix its kind is drawn from. */
export const canvasPinPath = (key: string, kind: CanvasKind): string => `${CANVAS_PIN_FOLDER}/${key}${CANVAS_FILE_SUFFIX[kind]}`

/** The placement of a new pinned canvas: half a row, one row tall, its reference attached. */
export function canvasPlacement(key: string, kind: CanvasKind, workspace: string): DashboardPlacement {
  const canvas: DashboardCanvasRef = { kind, title: CANVAS_LABELS[kind], workspace, path: canvasPinPath(key, kind) }
  return { id: canvasCardId(key), cols: CANVAS_CARD_COLS, rows: 1, canvas }
}

/** The placement of a pinned picture file: the card names the file as it is (nothing is written), titled by its name cut to the server's 40 characters. */
export function imagePlacement(key: string, workspace: string, path: string): DashboardPlacement {
  const name = path.slice(path.lastIndexOf('/') + 1)
  const canvas: DashboardCanvasRef = { kind: 'image', title: name.slice(0, CANVAS_TITLE_MAX), workspace, path }
  return { id: canvasCardId(key), cols: CANVAS_CARD_COLS, rows: 1, canvas }
}

/** How many canvas cards the layout holds (the server allows at most CANVAS_MAX_CARDS). */
export const canvasCount = (layout: DashboardLayout): number => layout.boards.reduce((n, b) => n + b.cards.filter((c) => c.canvas).length, 0)

/** Puts a canvas card at the end of Home. Home is where the owner lands; a board at its card limit or a layout at the canvas limit refuses. */
export function withCanvasCard(layout: DashboardLayout, card: DashboardPlacement): PinOutcome {
  const home = layout.boards.find((b) => b.id === HOME_BOARD_ID)
  if (!home || home.cards.length >= MAX_CARDS_PER_BOARD || canvasCount(layout) >= CANVAS_MAX_CARDS) return { ok: false, reason: 'full' }
  return { ok: true, layout: { boards: layout.boards.map((b) => (b.id === HOME_BOARD_ID ? { ...b, cards: [...b.cards, { ...card }] } : b)) } }
}
