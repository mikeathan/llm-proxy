import type { SavedKeysState, SavedKeysStatus, StoredKey } from '../types/savedKeys'
import type { StatusState } from '../types/ui'

// Keys the service names itself; a plain name reads better than the stored one.
const KNOWN_LABEL: Record<string, string> = {
  'modelhub:huggingface': 'Hugging Face account',
  'netaudit:footprint_breach_key': 'Network: breach service',
  'netaudit:router_ssh_key': 'Network: router sign-in',
  'netaudit:urlhaus_list': 'Network: known-bad list',
}

const CATEGORY_LABEL: Record<string, string> = {
  connector: 'Channel',
  search: 'Search',
  weather: 'Weather',
}

/** A stored key in words: "openai (2 keys)", "Search: brave". */
export function storedKeyLabel(key: StoredKey): string {
  if (key.provider) return key.count === 1 ? key.name : `${key.name} (${key.count} keys)`
  if (KNOWN_LABEL[key.name]) return KNOWN_LABEL[key.name]
  const [category, ...rest] = key.name.split(':')
  const label = CATEGORY_LABEL[category]
  return label ? `${label}: ${rest.join(':')}` : key.name
}

export const SAVED_KEYS_TAG: Record<SavedKeysState, { state: StatusState; label: string }> = {
  ok: { state: 'success', label: 'Encrypted and readable' },
  unreadable: { state: 'error', label: 'Cannot be read' },
  newer: { state: 'warning', label: 'Read only' },
}

const MASTER_KEY_PLACE: Record<SavedKeysStatus['key_source'], string> = {
  file: 'master.key, in the data folder',
  environment: 'The LLM_MASTER_KEY environment variable',
  system: 'Held by systemd, encrypted for this computer',
  elsewhere: 'The file LLM_MASTER_KEY_FILE names, outside the data folder',
}

export const masterKeyPlace = (source: SavedKeysStatus['key_source']): string => MASTER_KEY_PLACE[source]

/** How to put the right master key back, which depends on where the service reads it. */
export const masterKeyWayBack = (source: SavedKeysStatus['key_source']): string =>
  source === 'system'
    ? 'If you kept a copy of the right master key, run sudo ./setup.sh key on the server and enter it.'
    : 'If you have the right master key, put it back where it belongs with its master.key.hash and restart.'
