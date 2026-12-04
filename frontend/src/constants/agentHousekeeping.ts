// Words of the Agents · Tools extras (ADR-0110): the trust check, the change ledger, idle items and value watches.

export const TRUST_TITLE = 'Worth a look before saving'
export const TRUST_NOTE_TITLE = 'Good to know'

export const CHANGES_TITLE = 'Recent changes'
export const CHANGES_EMPTY = 'Nothing has been changed here yet. Each change to a source or panel is listed, and the newest can be undone.'
export const CHANGES_UNDO = 'Undo the last change'
export const CHANGES_UNDO_DONE = (what: string) => `Undone: ${what}`
export const CHANGES_NOT_UNDOABLE = 'It was changed again since, so it cannot be undone from here.'

export const IDLE_TITLE = 'Not used for a while'
export const IDLE_BODY = (days: number) => `These saved items have not been used for ${days} days. Remove what you no longer need, or choose Keep.`
export const IDLE_KEEP = 'Keep'
export const IDLE_UNKEEP = 'Stop keeping'
export const idleDays = (n: number) => `unused for ${n} days`

export const WATCHES_TITLE = 'Value watches'
export const WATCHES_INTRO = 'Look at one number of a source on a schedule and send one message when it crosses a line. No model is involved.'
export const WATCHES_EMPTY = 'No watches yet.'
export const WATCHES_ADD = 'Add a watch'
export const WATCHES_NO_CHANNEL_TITLE = 'Nowhere to send messages'
export const WATCHES_NO_CHANNEL_BODY = 'No connector is switched on, so a watch has nowhere to tell you. Turn one on first.'
export const WATCHES_NO_SOURCES = 'A watch reads a value a source already picks out. Add a source with a picked value first.'
export const WATCH_LABEL = 'Label'
export const WATCH_SOURCE = 'Source'
export const WATCH_READ = 'Read'
export const WATCH_FIELD = 'Value'
export const WATCH_LINE = 'Tell me when it'
export const WATCH_LINE_VALUE = 'Line'
export const WATCH_EVERY = 'Look every'
export const WATCH_SAVE = 'Save the watch'
export const WATCH_REMOVE = 'Remove'
export const WATCH_OP_WORDS = { above: 'goes above', below: 'goes below', changes: 'changes' } as const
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
export const SOURCE_FROM_HINT = 'Put {name} in the path where a value from that read goes, for example /items/{id}.'
