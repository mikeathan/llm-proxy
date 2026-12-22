import { WIDGET_ERROR_MAX, WIDGET_MAX_HEIGHT, WIDGET_MIN_HEIGHT } from '../constants/widgets'
import type { WidgetFrameMessage, WidgetTheme } from '../types/widgets'

/** Reads a message from the widget frame. It comes from code the owner did not write, so only three shapes pass, each held to its bounds. */
export function parseFrameMessage(data: unknown): WidgetFrameMessage | null {
  if (typeof data !== 'object' || data === null) return null
  const { type, height, text } = data as Record<string, unknown>
  if (type === 'widget-ready') return { type: 'ready' }
  if (type === 'widget-height' && typeof height === 'number' && Number.isFinite(height)) {
    return { type: 'height', height: Math.min(Math.max(Math.ceil(height), WIDGET_MIN_HEIGHT), WIDGET_MAX_HEIGHT) }
  }
  if (type === 'widget-error' && typeof text === 'string') return { type: 'error', text: text.replace(/\s+/g, ' ').trim().slice(0, WIDGET_ERROR_MAX) }
  return null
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
