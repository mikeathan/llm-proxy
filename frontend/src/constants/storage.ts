// Settings · Storage & logging · What is stored: the words of the data management card.
import type { StorageAction } from '../types/storage'
export const STORAGE_TITLE = 'What is stored'
export const STORAGE_INTRO = 'Everything this service keeps in its data folder, with its size. Something it does not recognise is listed under its own name. Sizes are measured at most once a minute.'
export const STORAGE_LOADING = 'Measuring the data folder'
export const STORAGE_FAILED = 'The data folder could not be measured.'
export const STORAGE_NOT_DESCRIBED = 'Not described: a file this version does not know'
export const STORAGE_STACK = 'Kept by the stack'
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
