import { ref, type Ref } from 'vue'
import { AssistantService } from '../../services/assistant/assistantService'
import { handOffDraft } from './useDraftHandoff'
import { chatDraftToPayload } from '../../utils/assistant/chatDraft'
import type { DraftReadyPayload } from '../../types/setup'

/**
 * "Turn this chat into an automation": asks the backend for a draft of the current conversation and hands it to the
 * new-automation form (the same hand-off a draft card's "Change it" uses). Nothing is saved here; the owner saves in the form.
 */
export function useChatAutomation(
  workspaceId: Ref<string>,
  sessionId: Ref<string | null | undefined>,
  open: (workspace: string, key: string) => void,
  fail: (message: string) => void,
) {
  const drafting = ref(false)

  async function start() {
    const session = sessionId.value
    if (!session || drafting.value) return
    drafting.value = true
    try {
      const draft = await AssistantService.draftAutomation(workspaceId.value, session)
      const payload: DraftReadyPayload = chatDraftToPayload(draft, workspaceId.value)
      open(workspaceId.value, handOffDraft(payload))
    } catch (e) {
      fail(e instanceof Error ? e.message : 'The draft could not be made.')
    } finally {
      drafting.value = false
    }
  }

  return { drafting, start }
}
