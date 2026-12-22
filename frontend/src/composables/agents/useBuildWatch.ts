import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ScriptsService } from '../../services/agents/scriptsService'
import { HttpError } from '../../services/httpClient'
import { markBuilding } from '../../utils/assistant/buildingSessions'
import { errorMessage } from '../../utils/errors'
import type { ScriptBuildStage, ScriptBuildView } from '../../types/agentHousekeeping'

const POLL_MS = 3000
/** After this long with no change the card says the model may be stuck. */
const STUCK_AFTER_SECONDS = 90

const STAGE_TEXT: Record<ScriptBuildStage, string> = {
  waiting: 'Waiting for the model to be free',
  asking: 'Sent to the model',
  loading: 'Loading the model (20 to 30 s)',
  thinking: 'The model is thinking',
  writing: 'The model is writing it',
  testing: 'Checking it',
  fixing: 'The model is writing it again',
}

/**
 * Follows one build the server runs, by id, until it is ready, failed or no longer kept (`gone`). The build outlives this card and the chat turn that
 * started it, so its conversation is marked as building for as long as it runs. `idle` says the build was already saved, so there is nothing to follow.
 */
export function useBuildWatch(id: string, conversationId: string, idle: () => boolean) {
  const build = ref<ScriptBuildView | null>(null)
  const gone = ref(false)
  const problem = ref('')
  let timer: ReturnType<typeof setTimeout> | undefined
  let left = false

  const state = computed(() => (gone.value ? 'gone' : build.value?.state ?? 'waiting'))
  const running = computed(() => state.value === 'waiting' || state.value === 'building')
  const stage = computed(() => STAGE_TEXT[build.value?.stage ?? 'waiting'] ?? 'Building')
  const quiet = computed(() => state.value === 'building' && (build.value?.idle_seconds ?? 0) >= STUCK_AFTER_SECONDS)

  async function poll(): Promise<void> {
    clearTimeout(timer)
    if (left || idle()) return
    try {
      build.value = await ScriptsService.build(id)
      problem.value = ''
    } catch (e) {
      if (e instanceof HttpError && e.status === 404) gone.value = true
      else problem.value = errorMessage(e, 'The build could not be read just now.')
    }
    // Asked for again here, after the wait, so a card that left meanwhile never leaves a timer behind.
    if (!left && running.value) timer = setTimeout(() => void poll(), POLL_MS)
  }

  async function cancel(): Promise<void> {
    try {
      await ScriptsService.cancel(id)
      await poll()
    } catch (e) {
      problem.value = errorMessage(e, 'The build was not stopped.')
    }
  }

  watch(() => running.value && !idle(), (on) => markBuilding(conversationId, on), { immediate: true })
  onMounted(() => void poll())
  onBeforeUnmount(() => {
    left = true
    clearTimeout(timer)
  })
  return { build, state, running, stage, quiet, problem, poll, cancel }
}
