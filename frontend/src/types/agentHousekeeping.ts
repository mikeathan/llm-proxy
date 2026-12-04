/** The Agents · Tools extras (ADR-0110): the trust check's findings, the change ledger, idle items and value watches. */

/** One thing the trust check found, in fixed words: a warning is worth reading before saving, a note is for information. */
export interface TrustFinding {
  level: 'warn' | 'note'
  text: string
}

/** One entry of the change ledger as the screen shows it: what happened, never the item itself. Only the newest can be undone. */
export interface ChangeEntry {
  at: string
  kind: 'source' | 'panel'
  name: string
  action: 'added' | 'changed' | 'removed'
  undoable: boolean
}

export interface ChangesAnswer {
  changes: ChangeEntry[]
}

/** What undoing the newest change did; a note asks for a key again when a removed source had one. */
export interface UndoAnswer {
  undone: string
  note?: string
}

export type IdleKind = 'source' | 'panel' | 'server'

/** A saved item that has gone unused for a month, or that the owner chose to keep. */
export interface IdleItem {
  kind: IdleKind
  name: string
  idle_days?: number
  kept?: boolean
}

export interface IdleAnswer {
  items: IdleItem[]
  idle_after_days: number
}

/** The lines a value watch can draw over a number. */
export type WatchOp = 'above' | 'below' | 'changes'

/** One value watch: a number a source's read picks, a line, and how often (seconds, 300 to 86400). */
export interface ValueWatch {
  id: string
  label: string
  source: string
  read: string
  field: string
  op: WatchOp
  value?: number
  every: number
  enabled: boolean
}

/** A watch with how its last look went. */
export interface WatchView extends ValueWatch {
  checked_at?: string
  current?: number
  shown?: string
  crossed?: boolean
  problem?: string
}

export interface WatchesAnswer {
  enabled: boolean
  watches: WatchView[]
  /** The connector types that are enabled now; none means a watch has nowhere to send its message. */
  channels: string[]
  max: number
}
