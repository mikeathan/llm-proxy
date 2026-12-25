import { isChoices } from './panelChoices'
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
export function panelCardCols(panel: Pick<PanelDef, 'pieces' | 'actions' | 'widget'>): DashboardCols {
  if (panel.widget) return PANEL_CARD_COLS.wide
  const wide = panel.pieces.filter((p) => WIDE_KINDS.includes(p.kind))
  if (wide.some((p) => p.kind === 'table' && (p.columns?.length ?? 0) > PANEL_NARROW_TABLE_COLUMNS)) return PANEL_CARD_COLS.wideTable
  if (wide.length) return PANEL_CARD_COLS.wide
  const readings = panel.pieces.length + (panel.actions?.length ? 1 : 0)
  if (readings <= 1) return PANEL_CARD_COLS.one
  if (readings === 2) return PANEL_CARD_COLS.two
  return readings <= PANEL_FEW_READINGS ? PANEL_CARD_COLS.few : PANEL_CARD_COLS.many
}

const KINDS: readonly PieceKind[] = ['number', 'status', 'text', 'list', 'table', 'chart', 'image']
const isText = (v: unknown): v is string => typeof v === 'string'
const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const optText = (v: unknown) => v === undefined || isText(v)

/** A piece as a stored or offered card carries it. */
export function isPiece(p: unknown): p is PanelPiece {
  return isRecord(p) && KINDS.includes(p.kind as PieceKind) && isText(p.title) && isText(p.tool)
    && (p.args === undefined || isRecord(p.args))
    && optText(p.path) && optText(p.unit) && optText(p.label) && optText(p.value) && optText(p.x) && optText(p.time)
    && optText(p.sort) && (p.top === undefined || typeof p.top === 'number') && optText(p.total)
    && (p.good === undefined || (Array.isArray(p.good) && p.good.every(isText)))
    && (p.columns === undefined || (Array.isArray(p.columns) && p.columns.every((c) => isRecord(c) && isText(c.label) && isText(c.path))))
}

/** What a piece does with the rows it reads, in words: "largest play_count first, top 5" or "sum of size_gb"; empty when it shows them as they come. */
export function rankWords(p: Pick<PanelPiece, 'sort' | 'top' | 'total' | 'value'>): string {
  const down = p.sort?.startsWith('-')
  return [
    p.total ? (p.total === 'count' ? 'count of the rows' : `${p.total} of ${p.value || 'the rows'}`) : '',
    p.sort ? `${down ? 'largest' : 'smallest'} ${down ? p.sort.slice(1) : p.sort} first` : '',
    p.top ? `top ${p.top}` : '',
  ].filter(Boolean).join(', ')
}

/** A panel as a stored or offered card carries it; anything that is not one is null, so a card never draws a shape it does not know. */
export function parsePanelDef(data: unknown): PanelDef | null {
  if (!isRecord(data) || !isText(data.id) || !data.id || !isText(data.title) || !Array.isArray(data.pieces) || !data.pieces.every(isPiece)) return null
  if (data.every !== undefined && typeof data.every !== 'number') return null
  if (data.manual !== undefined && typeof data.manual !== 'boolean') return null
  if (data.choices !== undefined && !isChoices(data.choices)) return null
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

// A cell longer than this wraps into a tall sliver when the other columns take the width.
const LONG_CELL = 24

/** Which table columns hold long text, so they keep a readable width and the table scrolls instead. An ISO time is drawn short, so it does not count. */
export function longTextColumns(rows: readonly string[][]): boolean[] {
  const width = rows.reduce((w, r) => Math.max(w, r.length), 0)
  return Array.from({ length: width }, (_, c) => rows.some((r) => (r[c] ?? '').length > LONG_CELL && !readableTime(r[c]!)))
}

/** Text cut at a word within max characters, with an ellipsis, and whether it was cut; short text is returned as it is. */
export function clampedText(text: string, max: number): { text: string; clipped: boolean } {
  if (text.length <= max) return { text, clipped: false }
  const cut = text.slice(0, max)
  const at = cut.lastIndexOf(' ')
  return { text: (at > max / 2 ? cut.slice(0, at) : cut).trimEnd() + '…', clipped: true }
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
// Text longer than this takes the card's full width: a sentence in a 150 px reading column is a tall, thin strip.
const LONG_TEXT_CHARS = 60
const MAX_STAT_COLUMNS = 4
const STAT_COLUMNS_OF_FIVE_OR_SIX = 3

/** Whether a piece is a long sentence, which takes the whole width and reads after the charts and lists rather than among the readings. */
export const isLongText = (p: Pick<PieceView, 'kind' | 'value'>): boolean => p.kind === 'text' && (p.value?.length ?? 0) > LONG_TEXT_CHARS

const READING_GROUP: Record<PieceKind, number> = { number: 0, status: 0, text: 0, chart: 1, image: 1, list: 2, table: 3 }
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

/** A true or false on its own reads as Yes or No; any other text is as it came. */
export const plainWord = (value: string): string => (value === 'true' ? 'Yes' : value === 'false' ? 'No' : value)

/** Whether a panel's only piece has a title that says no more than the heading above it (the same words, or their start), so it is not drawn twice. */
export const repeatsHeading = (pieces: readonly Pick<PieceView, 'title'>[], heading: string | undefined): boolean =>
  pieces.length === 1 && !!heading && heading.trim().toLowerCase().startsWith(pieces[0]!.title.trim().toLowerCase())

/** A table cell as drawn: a dash when empty; a number with a long decimal to two places; whole numbers and text as they came (a year is not "2,024"). */
export function cellText(cell: string, key: number | null | undefined): string {
  if (cell === '') return '—'
  return typeof key === 'number' && Number.isFinite(key) && !Number.isInteger(key) ? readingNumber(key) : cell
}

// A usable chart (P3): a rounded axis, points as shares of the plot (so the dot, the line and the crosshair share one box), labelled times, the nearest point.
const TARGET_TICK_COUNT = 3
const MAX_TICKS = 6
const FLAT_SPREAD = 0.1
const TICK_DECIMALS = 10

/** The y axis for values from lo to hi: round numbers (1, 2, 5 times a power of ten) that cover the data, about three of them. */
export function niceTicks(lo: number, hi: number): { lo: number; hi: number; ticks: number[] } {
  if (lo === hi) {
    const pad = Math.abs(lo) * FLAT_SPREAD || 1
    return { lo: lo - pad, hi: hi + pad, ticks: [lo] }
  }
  const raw = (hi - lo) / (TARGET_TICK_COUNT - 1)
  const power = 10 ** Math.floor(Math.log10(raw))
  const mantissa = raw / power
  let step = (mantissa <= 1 ? 1 : mantissa <= 2 ? 2 : mantissa <= 5 ? 5 : 10) * power
  while ((Math.ceil(hi / step) - Math.floor(lo / step)) + 1 > MAX_TICKS) step *= 2
  const first = Math.floor(lo / step)
  const last = Math.ceil(hi / step)
  const clean = (n: number) => Number(n.toFixed(TICK_DECIMALS))
  return { lo: clean(first * step), hi: clean(last * step), ticks: Array.from({ length: last - first + 1 }, (_, i) => clean((first + i) * step)) }
}

/**
 * Where a chart's points sit: x and y as shares of the plot (0 to 1, y from the top), the y axis, and the line and the area as points on a
 * 100 by 100 box. null under two points: there is nothing to draw a line through.
 */
export function chartGeometry(points: readonly PanelPoint[]): { xs: number[]; ys: number[]; axis: ReturnType<typeof niceTicks>; line: string; area: string } | null {
  if (points.length < 2) return null
  const ys = points.map((p) => p.y)
  const axis = niceTicks(Math.min(...ys), Math.max(...ys))
  const span = axis.hi - axis.lo
  const xs = points.map((_, i) => i / (points.length - 1))
  const down = ys.map((y) => (span === 0 ? 0.5 : 1 - (y - axis.lo) / span))
  const at = (x: number, y: number) => `${round(x * 100)},${round(y * 100)}`
  const line = xs.map((x, i) => at(x, down[i]!)).join(' ')
  return { xs, ys: down, axis, line, area: `${line} ${at(1, 1)} ${at(0, 1)}` }
}

const label = (x: string | number): { text: string; title: string } => {
  const t = typeof x === 'string' ? readableTime(x) : null
  return t ?? { text: String(x), title: String(x) }
}

/** One point's x as words: a time as day and clock, anything else as it is; the title carries the long form. */
export const pointLabel = label

/**
 * The labels under a chart's x axis: the first, middle and last point (the first and last when there are only two), each with its place
 * on the axis; null when x is only the point number, which tells a reader nothing.
 */
export function xLabels(points: readonly PanelPoint[]): { text: string; title: string; at: number }[] | null {
  if (points.length < 2 || points.every((p, i) => p.x === i)) return null
  const last = points.length - 1
  const picks = last >= 2 ? [0, Math.round(last / 2), last] : [0, last]
  return picks.map((i) => ({ ...label(points[i]!.x), at: i / last }))
}

/** The point nearest a place on the plot (0 at the left, 1 at the right), kept inside the series. */
export function nearestPoint(share: number, count: number): number {
  if (count <= 1) return 0
  return Math.min(count - 1, Math.max(0, Math.round(share * (count - 1))))
}

/** The only addresses a picture part is drawn from: a data address of a type the server accepts (the same list as `rasterType` in stacks/agents/panels). */
export const isPictureAddress = (image: string | undefined): image is string => !!image && /^data:image\/(png|jpeg|gif|webp);base64,/.test(image)
