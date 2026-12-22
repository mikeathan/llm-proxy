// Words of the Agents · Tools extras (ADR-0110): the trust check, undo, idle items and value watches.

export const TRUST_TITLE = 'Worth a look before saving'

export const REMOVED_TITLE = 'Recently removed'
export const REMOVED_RESTORE = 'Restore'
export const REMOVED_DELETE = 'Delete for good'
export const removedDeleteQuestion = (name: string) => ({ title: `Delete “${name}” for good?`, message: 'It can no longer be restored after this.', confirmText: REMOVED_DELETE })
/** The removed list shows the newest few until the owner asks for all. */
export const REMOVED_SHOWN = 5
export const removedCount = (n: number) => `${REMOVED_TITLE} · ${n}`
export const removedShowAll = (n: number) => `Show all ${n}`
export const REMOVED_SHOW_FEWER = 'Show fewer'
export const ALL_BACK = 'Everything is back as it was.'
export const removedRestored = (kind: string, name: string) => `The ${kind} ${name} is back.`

export const IDLE_KEEP = 'Keep'
export const IDLE_UNKEEP = 'Stop keeping'
export const idleLine = (days: number) => `Not used for ${days} days`

export const watchButton = (title: string) => `Watch ${title}`
export const WATCH_STOP = 'Stop watching'
export const WATCH_SAVE = 'Start watching'
export const WATCH_CANCEL = 'Cancel'
export const WATCH_LINE = 'Tell me when it'
export const WATCH_LINE_VALUE = 'Line'
export const WATCH_NAME = 'Name'
export const WATCH_EVERY = 'Check every'
export const WATCH_MORE = 'More options'
export const WATCH_NOW = (shown: string) => `Now ${shown}`
export const WATCH_NO_CHANNEL = 'No connector is switched on, so a message has nowhere to go. Switch one on in Settings first.'
export const WATCH_FULL = (max: number) => `${max} watches is the most. Stop one first.`
export const WATCH_STARTED = (label: string) => `${label} is watched`
export const WATCH_STOPPED = (label: string) => `${label} is no longer watched`
export const WATCH_LAST = (shown: string) => `last ${shown}`
/** A watch on a core read names this as its source: no saved source can be called it (a source name is letters, digits and hyphens). */
export const CORE_WATCH_SOURCE = '@core'
export const CORE_WATCHING = 'Watching this computer'
/** The one core read a number can be watched on: this computer's use. The paths are the numbers of its answer, the same list as the stack's `machineWatchFields`. */
export const MACHINE_TOOL = 'machine'
export const MACHINE_WATCH_PATHS = [
  'cpu_percent', 'memory_percent',
  ...(['system', 'home'] as const).flatMap((disk) => (['used_percent', 'free_gb', 'total_gb'] as const).map((k) => `disks.${disk}.${k}`)),
] as const
export const WATCH_OP_WORDS = { above: 'goes above', below: 'goes below', changes: 'changes', moves: 'moves by more than' } as const
export const WATCH_EVERY_CHOICES = [
  { seconds: 300, label: '5 minutes' },
  { seconds: 900, label: '15 minutes' },
  { seconds: 3600, label: 'hour' },
  { seconds: 21600, label: '6 hours' },
  { seconds: 86400, label: 'day' },
] as const
export const WATCH_ID_MAX = 24

export const SOURCE_FROM_LABEL = 'Follows'
export const SOURCE_FROM_NONE = 'No other read'
export const SOURCE_FROM_HINT = 'Put {name} in the path, or inside a string of a POST body, where a value from that read goes, for example /items/{id}.'
