import { ref, type Ref } from 'vue'
import { AssistantService } from '../../services/assistant/assistantService'
import { handOffGoal } from '../reminders/goalHandoff'

/**
 * "Make this a goal": asks the backend what the current conversation started from (no model is called) and hands it to the
 * Reminders page's new-goal form. Nothing is saved here; the owner reads the form and starts the goal.
 */
export function useChatGoal(
  workspaceId: Ref<string>,
  sessionId: Ref<string | null | undefined>,
  open: (key: string) => void,
  fail: (message: string) => void,
) {
  const drafting = ref(false)

  async function start() {
    const session = sessionId.value
    if (!session || drafting.value) return
    drafting.value = true
    try {
      const seed = await AssistantService.draftGoal(workspaceId.value, session)
      open(handOffGoal(seed))
    } catch (e) {
      fail(e instanceof Error ? e.message : 'The goal could not be started from this chat.')
    } finally {
      drafting.value = false
    }
  }

  return { drafting, start }
}
