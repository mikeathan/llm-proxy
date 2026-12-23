import { CORE_WATCH_SOURCE, MACHINE_TOOL, MACHINE_WATCH_PATHS, WATCH_ID_MAX, WATCH_OP_WORDS } from '../constants/agentHousekeeping'
import { SOURCE_TOOL_PREFIX } from '../constants/panels'
import type { HttpSource, PanelPiece, SourceField } from '../types/panels'
import { refreshLabel } from './panels'
import { formatBase, unitKind } from './units'
import type { UnitKind, ValueWatch, WatchOp, WatchTarget } from '../types/agentHousekeeping'

/** A watch's name (its id) made from its label: lower-case letters, digits and hyphens, starting with a letter, 24 characters at most. */
export function watchId(label: string, taken: string[]): string {
  const base = label.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^[^a-z]+/, '').replace(/-+$/, '').slice(0, WATCH_ID_MAX - 3).replace(/-+$/, '') || 'watch'
  let id = base
  for (let n = 2; taken.includes(id); n++) id = `${base}-${n}`
  return id
}

/**
 * What a number piece of a panel can be watched as, or null. A number that an HTTP source's read picks out can be watched, and so can a number of this
 * computer's use (the core's machine read); nothing else is read on a schedule, so a piece of another tool, of a read that does not pick that path, or
 * of another kind has no Watch button.
 */
export function watchTarget(piece: PanelPiece | undefined, sources: readonly HttpSource[]): WatchTarget | null {
  if (piece?.total) return null // a total of many rows is no field a watch can read
  if (piece?.kind === 'number' && piece.tool === MACHINE_TOOL && (MACHINE_WATCH_PATHS as readonly string[]).includes(piece.path ?? '')) {
    return { source: CORE_WATCH_SOURCE, read: MACHINE_TOOL, field: piece.path!, label: piece.title, ...(piece.unit ? { unit: piece.unit } : {}) }
  }
  if (!piece || piece.kind !== 'number' || !piece.path || !piece.tool.startsWith(SOURCE_TOOL_PREFIX)) return null
  const read = piece.args?.read
  if (typeof read !== 'string') return null
  const source = sources.find((s) => s.name === piece.tool.slice(SOURCE_TOOL_PREFIX.length))
  const field = source?.reads.find((r) => r.name === read)?.fields?.find((f) => f.path === piece.path)
  return source && field ? { source: source.name, read, field: field.path, label: field.label || piece.title, unit: field.unit, kind: unitKind(field.unit) } : null
}

/** The unit written after a number of this computer's use: a percent or gigabytes. */
export const coreUnitOf = (field: string): string => (field.endsWith('_percent') ? '%' : field.endsWith('_gb') ? ' GB' : '')

/** A proposed watch in one plain sentence for its card. The line is in the base unit (bytes, seconds), so a size or a time is written in words, and a number of this computer carries its unit. */
export function draftSentence(w: ValueWatch, kind?: UnitKind): string {
  const phrase = watchPhrase(w, kind) + (w.source === CORE_WATCH_SOURCE && (w.op === 'above' || w.op === 'below') ? coreUnitOf(w.field) : '')
  return `Tell me when ${w.label} ${phrase}, checked ${refreshLabel(w.every).toLowerCase()}.`
}

/** The unit a plain number's line is drawn in: the field's own. A time or a size is typed in a unit chosen in the form (domain/units). */
export const lineUnit = (field: Pick<SourceField, 'unit'> | undefined): string => (unitKind(field?.unit) ? '' : field?.unit ?? '')

/** What a watch sends: the line only for above and below. */
export function watchOf(f: { id: string; label: string; source: string; read: string; field: string; op: WatchOp; value: number; every: number }): ValueWatch {
  return { id: f.id, label: f.label.trim(), source: f.source, read: f.read, field: f.field, op: f.op, ...(f.op === 'changes' ? {} : { value: f.value }), every: f.every, enabled: true }
}

/** A watch as one phrase: "goes above 80", "goes above 5 GB", "changes". A time or a size is written the way the card draws it, not in seconds or bytes. */
export function watchPhrase(w: Pick<ValueWatch, 'op' | 'value'>, kind?: UnitKind): string {
  if (w.op === 'changes') return WATCH_OP_WORDS.changes
  // The line of a move is a percent of the last look, never in the field's own unit.
  if (w.op === 'moves') return `${WATCH_OP_WORDS.moves} ${w.value}%`
  return `${WATCH_OP_WORDS[w.op]} ${kind && w.value !== undefined ? formatBase(w.value, kind) : w.value}`
}
