import { childPath, itemPath, nameableKey } from './sources'
import type { AnswerHit, AnswerTableShape } from '../types/panels'

// The read explorer's logic (plan panels-redesign-and-read-explorer, F1): find values in a test's answer, see a list of objects as a table, and
// suggest the unit a key names. Every key and value is the service's own text and is only shown as text.

/** The most hits a search returns, and the most values it looks at, so a 1 MiB answer never stalls the page. */
const MAX_HITS = 100
const MAX_VISITS = 20000
const MAX_DEPTH = 10
/** The most columns a table shows, and how many of its first items name them. */
const MAX_COLUMNS = 12
const SHAPE_ITEMS = 20

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const isPlain = (v: unknown): boolean => v === null || ['string', 'number', 'boolean'].includes(typeof v)

/** A value as short text: a string quoted, anything else as JSON, cut at max characters. */
export function shortText(value: unknown, max: number): string {
  const text = typeof value === 'string' ? `"${value}"` : JSON.stringify(value) ?? String(value)
  return text.length > max ? text.slice(0, max - 1) + '…' : text
}

/** A value as the explorer writes it: text without quotes, a number as the service sent it (an id or a time is not grouped), nothing as a dash. */
export function plainText(value: unknown, max: number): string {
  const text = value === null || value === undefined ? '—' : typeof value === 'string' ? value : isPlain(value) ? String(value) : shortText(value, max)
  return text.length > max ? text.slice(0, max - 1) + '…' : text
}

const PREVIEW_NUMBERS = 2
const PREVIEW_MAX = 64
const counted = (n: number, one: string, many: string) => (n === 1 ? `1 ${one}` : `${n} ${many}`)

/**
 * One short line for a folded list or object, so the items of a list can be told apart without opening each: an object's first text (a date,
 * a name) and its first plain numbers by key; otherwise how many items or fields it holds.
 */
export function previewOf(value: unknown): string {
  if (Array.isArray(value)) return counted(value.length, 'item', 'items')
  if (!isObject(value)) return plainText(value, PREVIEW_MAX)
  const entries = Object.entries(value).filter(([k]) => nameableKey(k))
  if (!entries.length) return 'empty'
  const text = entries.find(([, v]) => typeof v === 'string' && v !== '')
  const numbers = entries.filter(([, v]) => typeof v === 'number' || typeof v === 'boolean').slice(0, PREVIEW_NUMBERS)
  const parts = [...(text ? [plainText(text[1], 32)] : []), ...numbers.map(([k, v]) => `${k} ${String(v)}`)]
  if (!parts.length) return counted(entries.length, 'field', 'fields')
  const line = parts.join(' · ')
  return line.length > PREVIEW_MAX ? line.slice(0, PREVIEW_MAX - 1) + '…' : line
}

/** The plain values whose key or text holds the question, with the path to pick each, under base ('' on a source, 'answer' in the builder). */
export function searchAnswer(answer: unknown, question: string, base = ''): AnswerHit[] {
  const q = question.trim().toLowerCase()
  if (!q) return []
  const hits: AnswerHit[] = []
  let visits = 0
  const walk = (value: unknown, path: string, key: string, depth: number) => {
    if (hits.length >= MAX_HITS || ++visits > MAX_VISITS || depth > MAX_DEPTH) return
    if (isPlain(value)) {
      const text = shortText(value, 80)
      if (key.toLowerCase().includes(q) || text.toLowerCase().includes(q)) hits.push({ path, key, text })
      return
    }
    if (Array.isArray(value)) return value.forEach((v, i) => walk(v, itemPath(path, value, i), key, depth + 1))
    if (isObject(value)) {
      for (const [k, v] of Object.entries(value)) if (nameableKey(k)) walk(v, childPath(path, k), k, depth + 1)
    }
  }
  walk(answer, base, '', 0)
  return hits
}

/** A list of objects as a table: the keys of plain values its first items have, or null when it is not such a list. */
export function tableShape(value: unknown): AnswerTableShape | null {
  if (!Array.isArray(value) || value.length === 0) return null
  const first = value.slice(0, SHAPE_ITEMS)
  if (!first.every(isObject)) return null
  const columns: string[] = []
  for (const item of first) {
    for (const [k, v] of Object.entries(item)) {
      if (columns.length < MAX_COLUMNS && isPlain(v) && nameableKey(k) && !columns.includes(k)) columns.push(k)
    }
  }
  return columns.length ? { columns, rows: value.length } : null
}

// The units a card knows (ADR-0109), by the way a key ends: camel case (sleepingSeconds, durationInMs) or snake case (uptime_ms).
const UNIT_ENDINGS: readonly [RegExp, string][] = [
  [/(Milliseconds|Millis|Ms|_ms|_millis)$/, 'ms'],
  [/(Seconds|Secs|_seconds|_secs)$/, 's'],
  [/(Minutes|Mins|_minutes|_mins)$/, 'min'],
  [/(Hours|_hours)$/, 'h'],
  [/(Days|_days)$/, 'd'],
  [/(Bytes|_bytes)$/, 'B'],
]

/** The unit a value's key names, or '' when it names none a card knows. */
export function unitOf(path: string): string {
  const key = path.replace(/\[(\d+|\*)\]/g, '').split('.').pop() ?? ''
  return UNIT_ENDINGS.find(([ending]) => ending.test(key))?.[1] ?? ''
}
