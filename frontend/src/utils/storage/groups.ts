import { STORAGE_GROUP_OTHER, STORAGE_GROUP_PEOPLE, STORAGE_GROUP_SERVICE, STORAGE_STACK_LABELS } from '../../constants/storage'
import { STACK_IDS } from '../../types/stacks'
import type { StorageGroup, StorageReport, StorageRow } from '../../types/storage'

// The owners whose rows are not a stack's file: the core's own stores and the people's workspaces.
const NOT_A_STACK = new Set(['core', 'people'])

const bySize = (a: StorageRow, b: StorageRow): number => b.bytes - a.bytes
const sum = (rows: readonly StorageRow[]): number => rows.reduce((n, r) => n + r.bytes, 0)

/**
 * The report as the page reads it: This service first (the core's own stores), then one group per stack that keeps files, then the workspaces
 * (the people's own work), then every file no kind names under "Other files". Largest first inside a group; each group carries its own total.
 * An unrecognised file is never dropped, only put last, so nothing hides.
 */
export function groupStorage(report: StorageReport): StorageGroup[] {
  const known = report.rows.filter((r) => r.described)
  const unknown = report.rows.filter((r) => !r.described)
  const groups: StorageGroup[] = []
  const make = (id: string, label: string, rows: StorageRow[], other = false): StorageGroup => ({ id, label, rows: [...rows].sort(bySize), bytes: sum(rows), other, colour: other ? null : groups.length })
  const core = known.filter((r) => r.owner === 'core')
  if (core.length) groups.push(make('core', STORAGE_GROUP_SERVICE, core))
  const stackOwners = [...new Set(known.filter((r) => !NOT_A_STACK.has(r.owner)).map((r) => r.owner))]
  const rank = (owner: string): number => { const i = (STACK_IDS as readonly string[]).indexOf(owner); return i < 0 ? STACK_IDS.length : i }
  for (const owner of stackOwners.sort((a, b) => rank(a) - rank(b) || a.localeCompare(b))) {
    groups.push(make(owner, STORAGE_STACK_LABELS[owner] ?? owner, known.filter((r) => r.owner === owner)))
  }
  if (report.workspaces) groups.push(make('people', STORAGE_GROUP_PEOPLE, [report.workspaces]))
  if (unknown.length) groups.push(make('other', STORAGE_GROUP_OTHER, unknown, true))
  return groups
}

// What kind of thing a row is, by its id for the core's own stores and by its file's ending for a stack's.
const CORE_ICONS: Record<string, string> = {
  settings: 'nav-settings', 'model-stats': 'nav-models', 'model-downloads': 'nav-models', 'model-tunes': 'nav-models', database: 'memory', meta: 'chat', runs: 'nav-activity',
  logs: 'terminal', profiles: 'edit', downloads: 'arrow-down', network: 'nav-network', dashboard: 'nav-overview', attention: 'bell', 'follow-ups': 'nav-reminders',
  restore: 'refresh', legacy: 'trash', workspaces: 'nav-workspaces',
}
const DATABASE = /\.db$/

/** The picture of a row: a database, a file of records, logs, conversations... */
export function storageIcon(row: StorageRow): string {
  return CORE_ICONS[row.id] ?? (row.entries.some((e) => DATABASE.test(e)) ? 'memory' : 'document')
}

/** A long group shows its largest rows; the rest wait behind a button. One row more than the limit is shown rather than a button for it alone. */
export const STORAGE_FIRST_ROWS = 5
export function splitRows(rows: readonly StorageRow[], keep: (r: StorageRow) => boolean): { first: StorageRow[]; rest: StorageRow[] } {
  if (rows.length <= STORAGE_FIRST_ROWS + 1) return { first: [...rows], rest: [] }
  const first = rows.filter((r, i) => i < STORAGE_FIRST_ROWS || keep(r))
  return { first, rest: rows.filter((r) => !first.includes(r)) }
}

/**
 * The file name to show under a stack file's title, or "" when there is none to show: the stack titled the file in its own words, so the file
 * name is secondary text. The core's stores, the workspaces and an undescribed file (already titled by its name) show none.
 */
export function storageFileName(row: StorageRow): string {
  if (!row.described || !row.owner || NOT_A_STACK.has(row.owner) || row.entries.length !== 1) return ''
  const [file] = row.entries
  return file && file !== row.title ? file : ''
}
