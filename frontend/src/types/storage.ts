/** One kind of store under the data folder (GET /admin/api/system/storage). `described` is false for an entry no kind names: it is still listed, under its own name, so nothing hides. */
export interface StorageRow {
  id: string
  title: string
  /** "core", a stack's id, or "people" for the workspace folders. */
  owner: string
  entries: string[]
  bytes: number
  changed?: string
  /** Where it can be removed, in fixed words; absent when the page offers no way. */
  clean?: string
  described: boolean
  /** From a stack's own report: the most it lets the file reach, how many records it holds, the oldest one, and how long it keeps one (nanoseconds). */
  cap_bytes?: number
  records?: number
  oldest?: string
  keep_for?: number
}

/** A group of rows on the Storage card: the core's own stores, one stack's files, the workspaces, or the files nothing describes (`other`). */
export interface StorageGroup {
  id: string
  label: string
  rows: StorageRow[]
  /** The rows' sizes added up. */
  bytes: number
  other: boolean
  /** Its hue on the card (constants/dataColours); null for the files nothing describes. */
  colour: number | null
}

/** One button the Storage card offers on the Newsroom's file: the words, the question it asks first, and the line it says afterwards. */
export interface StorageAction {
  id: 'read-list' | 'feed'
  label: string
  ask: string
  confirm: string
  done: (n: number) => string
}

/** The data management report: the rows under the data folder, the workspace folders (size only) and the volume's free space. */
export interface StorageReport {
  root: string
  rows: StorageRow[]
  total: number
  workspaces?: StorageRow
  free: number
  size: number
  level: 'ok' | 'low' | 'critical' | 'unknown'
}

/** What a backup holds (backend backup.Summary): its manifest, and when staged for a restore, its files and bytes. */
export interface BackupSummary {
  format: number
  created: string
  version: string
  entries: string[]
  files: number
  bytes: number
}

/** GET /admin/api/system/restore: whether a checked upload waits for the restart that puts it in place. */
export interface PendingRestore {
  pending: boolean
  backup?: BackupSummary
}
