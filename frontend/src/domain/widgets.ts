import { WIDGET_ERROR_MAX, WIDGET_LOOK_FAULTS, WIDGET_LINES_MAX, WIDGET_MAX_HEIGHT, WIDGET_MEMORY_MAX, WIDGET_MIN_HEIGHT } from '../constants/widgets'
import type { PieceView, PanelPiece } from '../types/panels'
import type { WidgetFault, WidgetFrameMessage, WidgetReading, WidgetReadings, WidgetTheme } from '../types/widgets'
import { formatNumber } from './panels'

// The kinds of error the server takes (stacks/agents, widgetErrors). The frame's word for it is not trusted: any other is a plain Error.
const ERROR_NAMES = ['TypeError', 'ReferenceError', 'RangeError', 'SyntaxError', 'URIError', 'EvalError']

function faultOf(name: unknown, line: unknown): WidgetFault {
  return {
    name: ERROR_NAMES.find((n) => n === name) ?? 'Error',
    line: typeof line === 'number' && Number.isInteger(line) && line > 0 && line < WIDGET_LINES_MAX ? line : 0,
  }
}

function isJson(text: string): boolean {
  try {
    JSON.parse(text)
    return true
  } catch {
    return false
  }
}

/** Reads a message from the widget frame. It comes from code the owner did not write, so only five shapes pass, each held to its bounds. */
export function parseFrameMessage(data: unknown, tallest = WIDGET_MAX_HEIGHT): WidgetFrameMessage | null {
  if (typeof data !== 'object' || data === null) return null
  const { type, height, text, name, line, faults } = data as Record<string, unknown>
  if (type === 'widget-ready') return { type: 'ready' }
  if (type === 'widget-height' && typeof height === 'number' && Number.isFinite(height)) {
    return { type: 'height', height: Math.min(Math.max(Math.ceil(height), WIDGET_MIN_HEIGHT), tallest) }
  }
  if (type === 'widget-memory' && typeof text === 'string' && text.length <= WIDGET_MEMORY_MAX && isJson(text)) return { type: 'memory', text }
  if (type === 'widget-error' && typeof text === 'string') return { type: 'error', text: text.replace(/\s+/g, ' ').trim().slice(0, WIDGET_ERROR_MAX), at: faultOf(name, line) }
  // Built from the page's own list, so nothing but the four names goes on to the builder.
  if (type === 'widget-look' && Array.isArray(faults)) return { type: 'look', faults: WIDGET_LOOK_FAULTS.filter((f) => faults.includes(f)) }
  if (type === 'widget-clock') return clockOf(data as Record<string, unknown>)
  return null
}

/** The time of an experiment, as its frame tells it: a number of seconds and yes or no, whatever else was written there. */
function clockOf({ time, playing, seeking, moves, restarts, fresh }: Record<string, unknown>): WidgetFrameMessage | null {
  if (typeof time !== 'number' || !Number.isFinite(time)) return null
  return { type: 'clock', clock: { time: Math.max(0, time), playing: playing === true, seeking: seeking === true, moves: moves === true, restarts: restarts === true, fresh: fresh === true } }
}

// The widget's colour names and the design tokens they are.
const COLOURS: Record<string, string> = {
  panel: '--surface-raised', text: '--text-primary', muted: '--text-muted', line: '--border-control', accent: '--accent-brand', 'on-accent': '--text-on-accent',
  good: '--state-success', bad: '--state-error',
}

const CLEAR = /^(transparent|rgba\(0, 0, 0, 0\))$/

/** The colours of the page where a widget sits. Its background is the one behind it, as a real colour, so a canvas can be cleared with it. */
export function widgetTheme(at: Element, scheme: WidgetTheme['scheme']): WidgetTheme {
  const tokens = getComputedStyle(at)
  const theme: WidgetTheme = { scheme }
  for (const [name, token] of Object.entries(COLOURS)) {
    const value = tokens.getPropertyValue(token).trim()
    if (value) theme[name] = `rgb(${value})`
  }
  for (let el: Element | null = at; el; el = el.parentElement) {
    const behind = getComputedStyle(el).backgroundColor
    if (behind && !CLEAR.test(behind)) {
      theme.bg = behind
      break
    }
  }
  return theme
}

const numberText = (p: PieceView) => p.value ?? (p.number === undefined ? '' : [formatNumber(p.number), p.unit].filter(Boolean).join(' '))

// What a widget is given of a piece, by its kind: the finished values and nothing about where they came from (no tool, argument, path or error text). Each
// entry is what its builder was told to expect (core/widgetsource); a test there reads these lines.
function valueOf(p: PieceView): WidgetReading {
  switch (p.kind) {
    case 'number': return { text: numberText(p), number: p.number ?? p.raw ?? null, unit: p.unit ?? '' }
    case 'status': return { text: p.value ?? '', ok: p.ok ?? false }
    case 'text': return { text: p.value ?? '' }
    case 'list': return { items: (p.items ?? []).map((i) => ({ label: i.label, value: i.value ?? '' })) }
    case 'table': return { columns: p.columns ?? [], rows: p.rows ?? [], numbers: p.keys ?? null }
    case 'chart': return { points: (p.points ?? []).map((at) => ({ x: at.x, y: at.y })) }
    case 'image': return { image: p.image ?? '' }
    default: return { missing: true }
  }
}

/** The readings a widget is sent, by name, as plain data. With `held` every one is missing: the widget still runs and says it has none. */
export function widgetReadings(pieces: readonly PieceView[], held = false): WidgetReadings {
  const entry = (p: PieceView): WidgetReading => (held || p.problem ? { missing: true } : { ...valueOf(p), ...(p.kept ? { old: true as const } : {}) })
  return JSON.parse(JSON.stringify(Object.fromEntries(pieces.map((p) => [p.title, entry(p)])))) as WidgetReadings
}

/**
 * What was read for exactly the readings a widget is saved with. While a changed widget waits for its first read, the older view may hold other pieces: one
 * that is not in the saved list is left out, and one not read yet is missing.
 */
export function readingsFor(saved: readonly PanelPiece[], read: readonly PieceView[]): PieceView[] {
  return saved.map((s) => read.find((p) => p.title === s.title && p.kind === s.kind) ?? { kind: s.kind, title: s.title, problem: 'not read yet' })
}
