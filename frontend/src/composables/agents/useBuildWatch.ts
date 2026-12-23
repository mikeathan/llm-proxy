import { computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue'
import { ScriptsService } from '../../services/agents/scriptsService'
import { HttpError } from '../../services/httpClient'
import { holdBuild, markFollowed, releaseBuild } from './buildFollow'
import { errorMessage } from '../../utils/errors'
import type { FollowedBuild, ScriptBuildStage, ScriptBuildView } from '../../types/agentHousekeeping'

const POLL_MS = 3000
/** After this long with no change the card says the model may be stuck. */
const STUCK_AFTER_SECONDS = 90
const MINUTE_MS = 60_000

const STAGE_TEXT: Record<ScriptBuildStage, string> = {
  waiting: 'Waiting for the model to be free',
  asking: 'Sent to the model',
  loading: 'Loading the model (20 to 30 s)',
  thinking: 'The model is thinking',
  writing: 'The model is writing it',
  testing: 'Checking it',
  fixing: 'The model is writing it again',
  again: 'The first answer could not be used, so the model is asked again',
}

interface Options {
  /** The build was already saved, so there is nothing to follow. */
  idle: () => boolean
  /** Told each answer about the build. */
  onView?: (view: ScriptBuildView) => void
  /** The server no longer has the build; without it the build is simply `gone`. */
  onGone?: () => Promise<void> | void
}

/**
 * Follows one build the server runs, by id, until it is ready, failed or no longer kept (`gone`). The build outlives this card and the chat turn that
 * started it, so its conversation is marked as building for as long as it runs, and a card that leaves (or sits in a page kept in the background) hands it
 * over (buildFollow). A finished build is kept for a while only: `minutesLeft` counts that down, and the build is asked for again when it runs out and
 * when the owner comes back to the page, so a card never offers to save what is gone.
 */
export function useBuildWatch(about: FollowedBuild, options: Options) {
  const build = ref<ScriptBuildView | null>(null)
  const gone = ref(false)
  const problem = ref('')
  const minutesLeft = ref(0)
  let timer: ReturnType<typeof setTimeout> | undefined
  let here = false

  const state = computed(() => (gone.value ? 'gone' : build.value?.state ?? 'waiting'))
  const running = computed(() => state.value === 'waiting' || state.value === 'building')
  const stage = computed(() => STAGE_TEXT[build.value?.stage ?? 'waiting'] ?? 'Building')
  const quiet = computed(() => state.value === 'building' && (build.value?.idle_seconds ?? 0) >= STUCK_AFTER_SECONDS)

  async function poll(): Promise<void> {
    clearTimeout(timer)
    if (!here || options.idle()) return
    try {
      build.value = await ScriptsService.build(about.id)
      problem.value = ''
      options.onView?.(build.value)
    } catch (e) {
      if (e instanceof HttpError && e.status === 404) await (options.onGone ? options.onGone() : (gone.value = true))
      else problem.value = errorMessage(e, 'The build could not be read just now.')
    }
    next()
  }

  // Asked for again only after an answer, so a card that left meanwhile never leaves a timer behind.
  function next(): void {
    clearTimeout(timer)
    if (!here || options.idle() || gone.value) return
    if (running.value || problem.value) timer = setTimeout(() => void poll(), POLL_MS)
    else countDown(Date.now() + (build.value?.expires_in_seconds ?? 0) * 1000)
  }

  function countDown(until: number): void {
    const left = until - Date.now()
    minutesLeft.value = Math.max(0, Math.ceil(left / MINUTE_MS))
    if (state.value !== 'ready' || !build.value?.expires_in_seconds) return
    timer = setTimeout(() => (left > MINUTE_MS ? countDown(until) : void poll()), Math.min(MINUTE_MS, left + 1000))
  }

  async function cancel(): Promise<void> {
    try {
      await ScriptsService.cancel(about.id)
      await poll()
    } catch (e) {
      problem.value = errorMessage(e, 'The build was not stopped.')
    }
  }

  const following = () => running.value && !options.idle()
  const onVisible = () => { if (!document.hidden && !gone.value && state.value !== 'failed') void poll() }

  function arrive(): void {
    if (here) return
    here = true
    holdBuild(about)
    document.addEventListener('visibilitychange', onVisible)
    void poll()
  }
  function leave(): void {
    if (!here) return
    here = false
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', onVisible)
    releaseBuild(about, following())
  }

  watch(following, (on) => markFollowed(about, on), { immediate: true })
  onMounted(arrive)
  onActivated(arrive)
  onDeactivated(leave)
  onBeforeUnmount(leave)
  return { build, state, running, stage, quiet, problem, gone, minutesLeft, poll, cancel }
}
