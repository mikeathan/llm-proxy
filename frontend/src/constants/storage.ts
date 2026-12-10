// Settings · Storage & logging · What is stored: the words of the data management card.
import type { StorageAction } from '../types/storage'
export const STORAGE_TITLE = 'What is stored'
export const STORAGE_INFO = 'Everything this service keeps in its data folder, with its size, grouped by what keeps it. A file this version does not recognise is listed under Other files, so nothing hides. Sizes are measured at most once a minute. Press the (i) on a row to see where it can be removed.'
export const STORAGE_GROUP_SERVICE = 'This service'
export const STORAGE_GROUP_PEOPLE = 'Your workspaces'
export const STORAGE_GROUP_OTHER = 'Other files'
/** The words of a stack's group; a stack not listed here is named by its id. */
export const STORAGE_STACK_LABELS: Record<string, string> = { network: 'Network', agents: 'Agents', radio: 'Radio', reminders: 'Reminders', newsroom: 'Newsroom' }
export const STORAGE_PEOPLE_NOTE = 'Your own work: only its size is shown here.'
export const STORAGE_OTHER_NOTE = 'No part of this version names these. They may be left by an older version or another program; nothing here removes them.'
export const STORAGE_LOADING = 'Measuring the data folder'
export const STORAGE_FAILED = 'The data folder could not be measured.'
/** The Newsroom stack's file: it holds the watches, the feed, the dedup memory and the read list; two of those can be cleared here. */
export const STORAGE_NEWSROOM_ROW = 'stack:newsroom:watches.json'
const items = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`
export const STORAGE_NEWSROOM_ACTIONS: StorageAction[] = [
  { id: 'read-list', label: 'Clear the read list', confirm: 'Clear it', done: (n) => `Cleared ${items(n, 'item', 'items')} from the read list`,
    ask: 'Clears the list of what the watches read in the last 3 days; your alerts and what was already sent are kept, so nothing comes back as new.' },
  { id: 'feed', label: 'Clear the feed', confirm: 'Clear it', done: (n) => `Cleared ${items(n, 'alert', 'alerts')} from the feed`,
    ask: 'Removes every alert in the feed for good. What was already sent is remembered, so nothing comes back as new; items the model left out age out on their own.' },
]
export const STORAGE_CLEAR_FAILED = 'It could not be cleared.'
export const STORAGE_LEVEL_WORDS: Record<string, string> = {
  ok: 'Enough free space',
  low: 'The disk is getting full',
  critical: 'The disk is almost full: free some space',
  unknown: 'The free space could not be read',
}
export const storageTotalLine = (total: string, free: string, size: string): string => `${total} in the data folder · ${free} free of ${size}`
export const storageCapLine = (cap: string): string => `at most ${cap}`
export const storageRecordsLine = (n: number): string => `${n} ${n === 1 ? 'record' : 'records'}`

// Settings · Storage · Backup (plan service-review-backlog, phase 8): one copy of the data folder to download, and a restore from one.
export const BACKUP_TITLE = 'Backup'
export const BACKUP_INFO =
  'A backup holds your settings, models, conversations, memory, dashboards, reminders and what the stacks keep. It never holds API keys or your sign-in, so it is safe to keep elsewhere: after a restore on another computer, add the keys again on Models. Logs, run history and downloaded tables are left out, and so are your workspace folders: copy those yourself.'
export const BACKUP_LEAD = 'A copy of your settings, conversations and memory. API keys and sign-in are never in it.'
export const BACKUP_DOWNLOAD = 'Download backup'
export const BACKUP_DOWNLOADING = 'Preparing…'
export const BACKUP_RESTORE = 'Restore from file…'
export const BACKUP_UPLOADING = 'Checking the backup…'
export const BACKUP_ACCEPT = '.gz,.tgz,application/gzip'
export const BACKUP_DOWNLOAD_FAILED = 'The backup could not be made'
export const BACKUP_RESTORE_FAILED = 'The backup could not be restored'
export const BACKUP_PENDING_FAILED = 'The waiting restore could not be cancelled'
export const BACKUP_CANCEL = 'Cancel restore'
export const BACKUP_RESTART_NOW = 'Restart now'
export const restorePendingLine = (made: string): string => `The backup from ${made} is ready. It goes in place at the next restart.`
export const restorePrompt = (fileName: string) => ({
  title: 'Restore from this backup?',
  message: `${fileName} replaces the settings, conversations and memory it holds, then the backend restarts. What it replaces is kept until the next restore. API keys and sign-in stay as they are.`,
  type: 'warning',
  confirmText: 'Restore and restart',
} as const)
