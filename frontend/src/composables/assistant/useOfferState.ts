import type { Ref } from 'vue'
import { usePersistedState } from '../ui/usePersistedState'

/** Bumped when the stored shape of any offer list changes; older data is dropped, never migrated (offers are short-lived). */
const OFFER_STATE_VERSION = 1

/**
 * What the chat offered under an answer (next-step chips, setup cards, draft cards) kept in this browser, so a reload shows them
 * again and "Not now" stays said. Every value read back is checked by `parse`; anything else is dropped. Pass `storage` to use
 * another store (tests); without it the browser's own is used, and the offers live in memory only when there is none.
 */
export function useOfferState<T>(key: string, parse: (data: unknown) => T | null, fallback: T, storage?: Storage): Ref<T> {
  return usePersistedState(`assistant.${key}`, {
    version: OFFER_STATE_VERSION,
    parse,
    fallback,
    ...(storage ? { storage } : {}),
  })
}

/** The last `max` items, so a list kept across reloads cannot grow without bound. */
export function lastOf<T>(items: T[], max: number): T[] {
  return items.length > max ? items.slice(items.length - max) : items
}

export const isText = (v: unknown): v is string => typeof v === 'string'
export const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)

/** The service's own note on a draft, from the card's data; it is kept beside the draft, so it is never saved with it. */
export const noteOf = (data: unknown): string | undefined => (isRecord(data) && isText(data.note) && data.note.trim() ? data.note : undefined)
