import { reactive } from 'vue'

// Conversations whose script build is still running in the core. A build outlives the assistant turn that started it, so the session list's
// "Running" tag (which follows the turn) says nothing about it: the card marks its conversation here while the build runs, and the list reads it.
// A mark expires, so a build whose card was never read again cannot leave a conversation "Building" for good (the core's own limit is 10 minutes).
const MARK_MS = 11 * 60 * 1000
const marks = reactive(new Map<string, number>())

export function markBuilding(conversationId: string, building: boolean, now = Date.now()): void {
  if (!conversationId) return
  if (building) marks.set(conversationId, now + MARK_MS)
  else marks.delete(conversationId)
}

export function isBuilding(conversationId: string, now = Date.now()): boolean {
  const until = marks.get(conversationId)
  return until !== undefined && until > now
}
