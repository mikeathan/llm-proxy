import { ref } from 'vue'
import type { SourceDraft } from '../../types/panels'

// A source the assistant drafted, on its way from the chat card to the form on Agents · Tools. It lives in this tab only and is taken once:
// the form opens filled in, and the owner types the key, tests and saves.
const pending = ref<SourceDraft | null>(null)

export function useSourceDraftHandoff() {
  const hand = (draft: SourceDraft) => { pending.value = draft }
  function take(): SourceDraft | null {
    const draft = pending.value
    pending.value = null
    return draft
  }
  return { hand, take }
}
