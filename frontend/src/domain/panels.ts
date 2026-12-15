import { PANEL_CARD_COLS, PANEL_FEW_READINGS, PANEL_NARROW_TABLE_COLUMNS } from '../constants/panels'
import type { DashboardCols } from '../types/dashboard'
import type { PanelDef, PanelItem, PanelPiece, PanelPoint, PanelRefresh, PanelView, PieceKind, PieceView, TableSort } from '../types/panels'

/** A panel's card id on the dashboard: the prefix and the panel's own id (the server keeps ids within the dashboard's bound). */
export const PANEL_CARD_PREFIX = 'panel-'

export const panelCardId = (panelId: string): string => PANEL_CARD_PREFIX + panelId
export const isPanelCard = (cardId: string): boolean => cardId.startsWith(PANEL_CARD_PREFIX) && cardId.length > PANEL_CARD_PREFIX.length
export const panelIdOf = (cardId: string): string => cardId.slice(PANEL_CARD_PREFIX.length)

/** The pieces that need room of their own: a panel with one starts at half a row. */
const WIDE_KINDS: readonly PieceKind[] = ['list', 'table', 'chart']

/**
 * The width a panel's card starts at, from what it shows, so a single reading is not lost in a half-row card. Its buttons count as one
 * more reading. The owner's own width (Edit) is never changed by this: it only picks the width a card is placed at.
 */
export function panelCardCols(panel: Pick<PanelDef, 'pieces' | 'actions'>): DashboardCols {
  const wide = panel.pieces.filter((p) => WIDE_KINDS.includes(p.kind))
  if (wide.some((p) => p.kind === 'table' && (p.columns?.length ?? 0) > PANEL_NARROW_TABLE_COLUMNS)) return PANEL_CARD_COLS.wideTable
  if (wide.length) return PANEL_CARD_COLS.wide
  const readings = panel.pieces.length + (panel.actions?.length ? 1 : 0)
  if (readings <= 1) return PANEL_CARD_COLS.one
  if (readings === 2) return PANEL_CARD_COLS.two
  return readings <= PANEL_FEW_READINGS ? PANEL_CARD_COLS.few : PANEL_CARD_COLS.many
}

const KINDS: readonly PieceKind[] = ['number', 'status', 'text', 'list', 'table', 'chart']
const isText = (v: unknown): v is string => typeof v === 'string'
const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const optText = (v: unknown) => v === undefined || isText(v)

function isPiece(p: unknown): p is PanelPiece {
  return isRecord(p) && KINDS.includes(p.kind as PieceKind) && isText(p.title) && isText(p.tool)
    && (p.args === undefined || isRecord(p.args))
    && optText(p.path) && optText(p.unit) && optText(p.label) && optText(p.value) && optText(p.x) && optText(p.time)
    && (p.good === undefined || (Array.isArray(p.good) && p.good.every(isText)))
    && (p.columns === undefined || (Array.isArray(p.columns) && p.columns.every((c) => isRecord(c) && isText(c.label) && isText(c.path))))
}

/** A panel as a stored or offered card carries it; anything that is not one is null, so a card never draws a shape it does not know. */
export function parsePanelDef(data: unknown): PanelDef | null {
  if (!isRecord(data) || !isText(data.id) || !data.id || !isText(data.title) || !Array.isArray(data.pieces) || !data.pieces.every(isPiece)) return null
  if (data.every !== undefined && typeof data.every !== 'number') return null
  if (data.manual !== undefined && typeof data.manual !== 'boolean') return null
  return data as unknown as PanelDef
}

/** The server's default refresh period, in seconds, for a panel saved without one. */
/** A panel is failing when any piece shows a problem, as the server counts it (View.Health): a kept reading from a quiet sensor is not a fault. */
export const isFailing = (view: Pick<PanelView, 'pieces'>): boolean => view.pieces.some((p) => !!p.problem)

const MAX_TITLE_FOR_PROMPT = 60

/**
 * The sentence the card's Fix button gives the assistant: the panel's saved id (check_setup matches panels by it) and its title for the
 * reader. It carries no word of the problem: that text is a tool's, and the assistant reads it with check_setup.
 */
export function fixPanelPrompt(panel: Pick<PanelDef, 'id' | 'title'>): string {
  const title = panel.title.replace(/\s+/g, ' ').trim().slice(0, MAX_TITLE_FOR_PROMPT)
  return `My "${title}" dashboard card (panel id ${panel.id}) shows an error. Check what is saved and fix it.`
}

/**
 * The sentence the Fix button on an HTTP source row puts in the assistant's box: the source's saved name and the read that failed, and no word of
 * the problem (a service's text). check_setup finds a source by that name.
 */
export function fixSourcePrompt(source: { name: string }, read: string): string {
  const name = source.name.replace(/\s+/g, ' ').trim().slice(0, MAX_TITLE_FOR_PROMPT)
  const which = read.trim() ? `, read "${read.replace(/\s+/g, ' ').trim().slice(0, MAX_TITLE_FOR_PROMPT)}"` : ''
  return `My "${name}" HTTP source${which} failed its test. Check what is saved and fix it.`
}

/**
 * The sentence the button on a stopped MCP server card puts in the assistant's box. No tool changes a server (check_setup says so), so it asks
 * what to check, not for a fix, and carries none of the problem text (a server's words).
 */
export function askServerPrompt(server: { name: string }): string {
  const name = server.name.replace(/\s+/g, ' ').trim().slice(0, MAX_TITLE_FOR_PROMPT)
  return `My "${name}" MCP server is not working. Check what is saved and tell me what to change.`
}

export const DEFAULT_EVERY = 60
/** The shortest refresh the server allows (owner decision P6). */
export const MIN_EVERY = 30

/** The longest refresh the server allows: a day. */
export const MAX_EVERY = 86400

/** How a panel refreshes, as the card's settings show it: manual, or its period as saved (kept within what the server allows), so saving never changes it. */
export function refreshOf(p: Pick<PanelDef, 'every' | 'manual'>): PanelRefresh {
  if (p.manual) return 'manual'
  return Math.min(Math.max(p.every ?? DEFAULT_EVERY, MIN_EVERY), MAX_EVERY)
}

/** A period in words: "Every 5 minutes", "Every hour", "Once a day". A period no preset names is still said plainly. */
export function refreshLabel(seconds: number): string {
  const each = (n: number, one: string, many: string) => (n === 1 ? `Every ${one}` : `Every ${n} ${many}`)
  if (seconds === MAX_EVERY) return 'Once a day'
  if (seconds % 86400 === 0) return each(seconds / 86400, 'day', 'days')
  if (seconds % 3600 === 0) return each(seconds / 3600, 'hour', 'hours')
  if (seconds % 60 === 0) return each(seconds / 60, 'minute', 'minutes')
  return each(seconds, 'second', 'seconds')
}

/** The panel with a refresh chosen in the card's settings. */
export function withRefresh(p: PanelDef, r: PanelRefresh): PanelDef {
  return r === 'manual' ? { ...p, manual: true } : { ...p, every: r, manual: false }
}

/** How long a card waits between reads of its panel, or null when it reads only when shown and on Refresh. */
export function pollMs(p: Pick<PanelDef, 'every' | 'manual'>): number | null {
  if (p.manual) return null
  return Math.max(p.every ?? DEFAULT_EVERY, MIN_EVERY) * 1000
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

const EPOCH_MS_DIGITS = 12
const EPOCH_S_DIGITS = 9

/** A reading's own time (a piece's `at`) as an ISO time: an ISO or date text, or a Unix time in seconds or milliseconds; null when it is none. */
export function readingTime(at: string): string | null {
  const text = at.trim()
  if (/^\d+(\.\d+)?$/.test(text)) {
    const digits = text.split('.')[0]!.length
    if (digits < EPOCH_S_DIGITS) return null
    const ms = digits >= EPOCH_MS_DIGITS ? Number(text) : Number(text) * 1000
    return new Date(ms).toISOString()
  }
  const ms = Date.parse(text)
  return Number.isNaN(ms) ? null : new Date(ms).toISOString()
}

/** The next sort after a click on a column heading: ascending, then descending, then the order the answer came in. */
export function nextSort(current: TableSort | undefined, col: number): TableSort | undefined {
  if (!current || current.col !== col) return { col, dir: 'asc' }
  return current.dir === 'asc' ? { col, dir: 'desc' } : undefined
}

/**
 * The order to show a table's rows in: by a column's number when both cells have one (so 45s comes before 1h 29m), else by its text with
 * numbers inside it in order (Film 2 before Film 10). An empty cell is always last, whichever way the column goes.
 */
export function sortedRows(rows: readonly string[][], keys: readonly (readonly (number | null)[])[] | undefined, sort: TableSort | undefined): number[] {
  const order = rows.map((_, i) => i)
  if (!sort) return order
  const sign = sort.dir === 'asc' ? 1 : -1
  const empty = (i: number) => (rows[i]?.[sort.col] ?? '') === ''
  return order.sort((a, b) => {
    if (empty(a) || empty(b)) return Number(empty(a)) - Number(empty(b))
    const ka = keys?.[a]?.[sort.col]
    const kb = keys?.[b]?.[sort.col]
    const by = typeof ka === 'number' && typeof kb === 'number' ? ka - kb : rows[a]![sort.col]!.localeCompare(rows[b]![sort.col]!, undefined, { numeric: true, sensitivity: 'base' })
    return by * sign || a - b
  })
}

// How a card adapts to what it was given (hardening 2026-12-05). Fixed code over the reading's shape and unit, inside the six kinds: the model
// drafts nothing of it, so a draft costs no more and a card can only draw text and widths (ADR-0097). Each is pure and cheap, computed once per view.

const groupedNumbers = new Intl.NumberFormat('en', { maximumFractionDigits: 2 })

/** A number a person reads: thousands grouped, at most two decimals. */
export const readingNumber = (n: number): string => groupedNumbers.format(n)

/** How full a percent reading is, 0 to 1, for a thin meter under the number; null for any other unit or a reading that is not a number. */
export function meterFraction(p: Pick<PieceView, 'unit' | 'number'>): number | null {
  if (p.unit !== '%' || typeof p.number !== 'number' || !Number.isFinite(p.number)) return null
  return Math.min(Math.max(p.number, 0), 100) / 100
}

const PLAIN_NUMBER = /^-?\d{1,3}(,\d{3})*(\.\d+)?$|^-?\d+(\.\d+)?$/

/**
 * A bar for each list item, as a share of the largest, when the list is a ranking: two or more items and every value a plain number (no unit,
 * none negative, the largest above zero). A list of sizes or durations in mixed units, or with a gap, is left as a list.
 */
export function listBars(items: readonly PanelItem[]): number[] | null {
  if (items.length < 2) return null
  const values: number[] = []
  for (const it of items) {
    if (!it.value || !PLAIN_NUMBER.test(it.value)) return null
    const n = Number(it.value.replace(/,/g, ''))
    if (!Number.isFinite(n) || n < 0) return null
    values.push(n)
  }
  const max = Math.max(...values)
  return max > 0 ? values.map((v) => v / max) : null
}

/** Which table columns are numbers: every filled cell in the column has a number key. A table with no keys has none. */
export function numericColumns(rows: readonly string[][], keys: readonly (readonly (number | null)[])[] | undefined): boolean[] {
  const width = rows.reduce((w, r) => Math.max(w, r.length), 0)
  return Array.from({ length: width }, (_, c) => {
    let any = false
    for (let r = 0; r < rows.length; r++) {
      if ((rows[r]?.[c] ?? '') === '') continue
      if (typeof keys?.[r]?.[c] !== 'number') return false
      any = true
    }
    return any
  })
}

/** The last, lowest and highest value of a chart, and whether there are enough points to draw a line (two); null with no points. */
export function chartSummary(points: readonly PanelPoint[]): { last: number; min: number; max: number; line: boolean } | null {
  if (!points.length) return null
  const ys = points.map((p) => p.y)
  return { last: ys[ys.length - 1]!, min: Math.min(...ys), max: Math.max(...ys), line: points.length >= 2 }
}

/** Text cut at a word within max characters, with an ellipsis, and whether it was cut; short text is returned as it is. */
export function clampedText(text: string, max: number): { text: string; clipped: boolean } {
  if (text.length <= max) return { text, clipped: false }
  const cut = text.slice(0, max)
  const at = cut.lastIndexOf(' ')
  return { text: (at > max / 2 ? cut.slice(0, at) : cut).trimEnd() + '…', clipped: true }
}

/**
 * What a chart's frame says: its first and last x (a time shortened to day and hour; none when x is only the point's number, which tells a
 * reader nothing) and where the last value sits from the top, 0 to 1, so the card can mark it. null under two points: nothing to frame.
 */
export function chartAxis(points: readonly PanelPoint[]): { first: string; last: string; lastY: number } | null {
  if (points.length < 2) return null
  const ys = points.map((p) => p.y)
  const lo = Math.min(...ys)
  const span = Math.max(...ys) - lo
  const lastY = span === 0 ? 0.5 : 1 - (points[points.length - 1]!.y - lo) / span
  if (points.every((p, i) => p.x === i)) return { first: '', last: '', lastY }
  const label = (x: string | number): string => {
    return (typeof x === 'string' ? readableTime(x)?.text : undefined) ?? String(x)
  }
  return { first: label(points[0]!.x), last: label(points[points.length - 1]!.x), lastY }
}

/**
 * A cell, label or value that is exactly an ISO time, as a person reads it: "2 Dec, 09:30" ("2 Dec 2025, 09:30" in another year), with the
 * full time as its title; null for anything else. Display only: a table still sorts on the text it was given.
 */
export function readableTime(value: string, now: Date = new Date()): { text: string; title: string } | null {
  if (value.length < 16 || value.length > 40) return null
  const iso = textTime(value)
  if (!iso) return null
  const at = new Date(iso)
  const year = at.getFullYear() === now.getFullYear() ? {} : { year: 'numeric' as const }
  return {
    text: at.toLocaleString(undefined, { day: 'numeric', month: 'short', ...year, hour: '2-digit', minute: '2-digit' }),
    title: at.toLocaleString(undefined, { dateStyle: 'full', timeStyle: 'medium' }),
  }
}

const ISO_TIME = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2}(\.\d+)?)?(Z|[+-]\d{2}:?\d{2})?$/

/** A text value that is exactly an ISO date and time, as an ISO time (so the card can say how long ago); null for anything else. */
export function textTime(value: string): string | null {
  const text = value.trim()
  if (!ISO_TIME.test(text)) return null
  const ms = Date.parse(text)
  return Number.isNaN(ms) ? null : new Date(ms).toISOString()
}

// How a card reads (the cards redesign, P1): the readings first, then what needs room; stats in even rows; a missing cell is a dash.
const LONG_TEXT_CHARS = 60
const MAX_STAT_COLUMNS = 4
const STAT_COLUMNS_OF_FIVE_OR_SIX = 3

/** Whether a piece is a long sentence, which takes the whole width and reads after the charts and lists rather than among the readings. */
export const isLongText = (p: Pick<PieceView, 'kind' | 'value'>): boolean => p.kind === 'text' && (p.value?.length ?? 0) > LONG_TEXT_CHARS

const READING_GROUP: Record<PieceKind, number> = { number: 0, status: 0, text: 0, chart: 1, list: 2, table: 3 }
const LONG_TEXT_GROUP = 4

/**
 * The order a card draws its pieces in, as the indexes of the saved pieces: readings (numbers, statuses, short text), then charts, lists, tables,
 * then long text; the saved order is kept inside each group. A piece keeps its own index for its watch and its sort, whatever its place on screen.
 */
export function displayOrder(pieces: readonly Pick<PieceView, 'kind' | 'value'>[]): number[] {
  const group = (p: Pick<PieceView, 'kind' | 'value'>) => (isLongText(p) ? LONG_TEXT_GROUP : READING_GROUP[p.kind])
  return pieces.map((p, i) => ({ i, g: group(p) })).sort((a, b) => a.g - b.g || a.i - b.i).map((x) => x.i)
}

/** How many columns a row of `count` readings has: all of them up to four, three for five or six (3 + 2, 3 + 3, never one alone), else four. */
export function statColumns(count: number): number {
  if (count <= MAX_STAT_COLUMNS) return Math.max(count, 1)
  return count <= 6 ? STAT_COLUMNS_OF_FIVE_OR_SIX : MAX_STAT_COLUMNS
}

/** A table cell as drawn: a dash when empty; a number with a long decimal to two places; whole numbers and text as they came (a year is not "2,024"). */
export function cellText(cell: string, key: number | null | undefined): string {
  if (cell === '') return '—'
  return typeof key === 'number' && Number.isFinite(key) && !Number.isInteger(key) ? readingNumber(key) : cell
}
