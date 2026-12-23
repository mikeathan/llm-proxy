/** GET /admin/api/secrets/status: whether the saved keys can be read, and the names of what is stored. Never a value. */
export type SavedKeysState = 'ok' | 'unreadable' | 'newer'

export interface StoredKey {
  /** A provider's id, or `category:name` for a tool. */
  name: string
  provider: boolean
  count: number
}

export interface SavedKeysStatus {
  state: SavedKeysState
  key_source: 'file' | 'environment' | 'system' | 'elsewhere'
  stored: StoredKey[]
  /** Files kept when an unreadable store was started again. */
  set_aside: string[]
}
