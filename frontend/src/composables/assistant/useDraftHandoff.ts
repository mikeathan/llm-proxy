import type { DraftReadyPayload } from '../../types/setup'

/**
 * "Change it" on a draft card: the card hands its checked draft to the new-automation form through this one-shot store, so
 * the task text never rides in the URL. The route carries only the key; the form takes the draft once. A reload loses it
 * (the form opens blank), as a reload loses the card itself: drafts are live only.
 */
const pending = new Map<string, DraftReadyPayload>()
let handedOff = 0

/** Keeps the draft's own fields (never the card's) and returns the key the form takes it with. */
export function handOffDraft(draft: DraftReadyPayload): string {
  const key = `draft-${++handedOff}`
  const { name, task, trigger, tools, notes, network_grant, workspace_id } = draft
  pending.set(key, { name, task, trigger: { ...trigger }, tools: [...tools], ...(notes ? { notes: [...notes] } : {}), ...(network_grant !== undefined ? { network_grant } : {}), workspace_id })
  return key
}

/** The draft handed off under key, once; undefined for a key that is unknown, already taken, or absent. */
export function takeDraft(key: string | undefined): DraftReadyPayload | undefined {
  if (!key) return undefined
  const draft = pending.get(key)
  pending.delete(key)
  return draft
}
