// The text in a workspace's message box, kept across the chat being taken down. A 401 sends the user to the sign-in page,
// which has no shell, so the chat unmounts with a half-written message in its box; the router brings them back after
// signing in. In memory only (the page does not reload): a draft can hold anything, so it never reaches storage, and it
// is gone when the tab is.
import { ref } from 'vue'

const drafts = new Map<string, string>()

/** Remembers what is in the box; nothing (or only blanks) forgets the draft. */
export function stashDraft(workspaceId: string, text: string): void {
  if (text.trim()) drafts.set(workspaceId, text)
  else drafts.delete(workspaceId)
}

// A message put in a workspace's box from another page (the card of a drafted MCP read), with the draft tool its sentence asks for. The workspace
// view is kept alive, so a chat that is already mounted must hear about it: the chat watches this, takes the message once and adds it to its box
// after what is already there. Nothing is sent from here.
const staged = ref<Record<string, { text: string; tool?: string }>>({})

/** The messages waiting to be taken, by workspace. */
export const stagedDrafts = staged

/** Leaves a message for a workspace's chat to put in its box, with the tool its sentence asks for. */
export function stageDraft(workspaceId: string, text: string, tool?: string): void {
  staged.value = { ...staged.value, [workspaceId]: { text, ...(tool ? { tool } : {}) } }
}

/** Takes the waiting message of a workspace, once. */
export function takeStaged(workspaceId: string): { text: string; tool?: string } | null {
  const found = staged.value[workspaceId]
  if (!found) return null
  const { [workspaceId]: _taken, ...rest } = staged.value
  staged.value = rest
  return found
}

/** The draft left in the box when the chat was last taken down, or "". */
export function peekDraft(workspaceId: string): string {
  return drafts.get(workspaceId) ?? ""
}
