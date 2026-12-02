import type { PanelDef, PanelPiece, PanelPoint, PieceKind } from '../types/panels'

/** A panel's card id on the dashboard: the prefix and the panel's own id (the server keeps ids within the dashboard's bound). */
export const PANEL_CARD_PREFIX = 'panel-'

export const panelCardId = (panelId: string): string => PANEL_CARD_PREFIX + panelId
export const isPanelCard = (cardId: string): boolean => cardId.startsWith(PANEL_CARD_PREFIX) && cardId.length > PANEL_CARD_PREFIX.length
export const panelIdOf = (cardId: string): string => cardId.slice(PANEL_CARD_PREFIX.length)

const KINDS: readonly PieceKind[] = ['number', 'status', 'text', 'list', 'table', 'chart']
const isText = (v: unknown): v is string => typeof v === 'string'
const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const optText = (v: unknown) => v === undefined || isText(v)

function isPiece(p: unknown): p is PanelPiece {
  return isRecord(p) && KINDS.includes(p.kind as PieceKind) && isText(p.title) && isText(p.tool)
    && (p.args === undefined || isRecord(p.args))
    && optText(p.path) && optText(p.unit) && optText(p.label) && optText(p.value) && optText(p.x)
    && (p.good === undefined || (Array.isArray(p.good) && p.good.every(isText)))
    && (p.columns === undefined || (Array.isArray(p.columns) && p.columns.every((c) => isRecord(c) && isText(c.label) && isText(c.path))))
}

/** A panel as a stored or offered card carries it; anything that is not one is null, so a card never draws a shape it does not know. */
export function parsePanelDef(data: unknown): PanelDef | null {
  if (!isRecord(data) || !isText(data.id) || !data.id || !isText(data.title) || !Array.isArray(data.pieces) || !data.pieces.every(isPiece)) return null
  if (data.every !== undefined && typeof data.every !== 'number') return null
  return data as unknown as PanelDef
}

/** The SVG polyline points of a line chart in a w × h box: x evenly spaced in order, y scaled to the values' own range (a flat line sits in the middle). */
export function chartPoints(points: readonly PanelPoint[], w: number, h: number): string {
  if (points.length === 0) return ''
  const ys = points.map((p) => p.y)
  const lo = Math.min(...ys)
  const hi = Math.max(...ys)
  const span = hi - lo
  const step = points.length > 1 ? w / (points.length - 1) : 0
  return points
    .map((p, i) => {
      const y = span === 0 ? h / 2 : h - ((p.y - lo) / span) * h
      return `${round(i * step)},${round(y)}`
    })
    .join(' ')
}

const round = (n: number) => Math.round(n * 10) / 10

/** The longest a piece's arguments are shown; the rest is cut with an ellipsis. */
const MAX_ARGS_TEXT = 160

/** A piece's fixed arguments as the owner reads them before approving the call: compact JSON, cut, or '' when there are none. */
export function argsText(args: Record<string, unknown> | undefined): string {
  if (!args || Object.keys(args).length === 0) return ''
  const text = JSON.stringify(args)
  return text.length > MAX_ARGS_TEXT ? text.slice(0, MAX_ARGS_TEXT - 1) + '…' : text
}

/** A number as a panel shows it: whole numbers as they are, others to at most two places. */
export function formatNumber(n: number): string {
  return Number.isInteger(n) ? String(n) : String(Math.round(n * 100) / 100)
}
