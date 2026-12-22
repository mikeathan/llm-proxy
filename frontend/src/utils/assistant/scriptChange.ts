import { ref } from 'vue'
import type { ScriptTarget } from '../../types/agentHousekeeping'

// The saved script the owner chose "Change it" on, kept in memory until the build card it leads to preselects it. It is only a preselection (the
// owner can change it on the card) and it never names a script to the model. To be exact about which card gets it: only a card offered AFTER the
// choice can take it (an older ready card in the chat never does), the first such card for that source claims it, it ends once the script was
// replaced, and it expires after half an hour. Module state on purpose; never stored.
const TARGET_TTL_MS = 30 * 60 * 1000
const target = ref<ScriptTarget | null>(null)

export function setScriptTarget(next: Pick<ScriptTarget, 'id' | 'title' | 'source'>, now = Date.now()): void {
  target.value = { ...next, at: now }
}

/** The script to preselect on the card `cardKey` (offered at `offeredAt`) for a build over this source, or null. */
export function scriptTargetFor(source: string, offeredAt: number | undefined, cardKey: string, now = Date.now()): ScriptTarget | null {
  const t = target.value
  if (!t || t.source !== source || offeredAt === undefined || offeredAt < t.at || now - t.at > TARGET_TTL_MS) return null
  if (t.claimedBy && t.claimedBy !== cardKey) return null
  t.claimedBy = cardKey
  return t
}

const OFFERED_NAME_CHARS = 48

/** A name from a request in whole words, for a card that came without one. */
export function nameFromRequest(request: string): string {
  const text = request.trim().replace(/\s+/g, ' ')
  if (text.length <= OFFERED_NAME_CHARS) return text
  const cut = text.slice(0, OFFERED_NAME_CHARS + 1)
  const at = cut.lastIndexOf(' ')
  return (at > 0 ? cut.slice(0, at) : cut.slice(0, OFFERED_NAME_CHARS)).replace(/[\s,;:(–-]+$/, '')
}

export function clearScriptTarget(): void {
  target.value = null
}
