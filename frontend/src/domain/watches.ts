import { WATCH_ID_MAX } from '../constants/agentHousekeeping'
import type { SourceRead } from '../types/panels'
import type { ValueWatch, WatchOp } from '../types/agentHousekeeping'

/** A watch's name (its id) made from its label: lower-case letters, digits and hyphens, starting with a letter, 24 characters at most. */
export function watchId(label: string, taken: string[]): string {
  const base = label.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^[^a-z]+/, '').replace(/-+$/, '').slice(0, WATCH_ID_MAX - 3).replace(/-+$/, '') || 'watch'
  let id = base
  for (let n = 2; taken.includes(id); n++) id = `${base}-${n}`
  return id
}

/** The picked values of a read the watch can look at. */
export const fieldsOf = (reads: SourceRead[], read: string) => reads.find((r) => r.name === read)?.fields ?? []

/** What a watch sends: the line only for above and below. */
export function watchOf(f: { id: string; label: string; source: string; read: string; field: string; op: WatchOp; value: number; every: number }): ValueWatch {
  return { id: f.id, label: f.label.trim(), source: f.source, read: f.read, field: f.field, op: f.op, ...(f.op === 'changes' ? {} : { value: f.value }), every: f.every, enabled: true }
}
