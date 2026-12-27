import { computed, ref, watch } from 'vue'
import { BUILD_QUIET_SECONDS } from '../../constants/drafts'
import type { ScriptBuildView } from '../../types/agentHousekeeping'
import type { LabBuildStep } from '../../types/lab'

/** How many speeds are kept to draw. */
const SPEEDS_KEPT = 40
/** The speed that is said is the mean of the last few, because a model writes in bursts. */
const SPEEDS_SAID = 5
/** Two answers closer together than this say little about the speed: a press reads the experiment again between two polls. */
const MIN_GAP_MS = 1000
const MS_PER_SECOND = 1000

interface Mark { part: string; tokens: number; at: number }

/**
 * What a running build has done, worked out from the counts each poll brings (the text itself is read by useBuildWritten): the steps this page saw it
 * reach, how fast it writes and whether it has gone quiet. The count starts again at zero with each stage and each try, so a speed is only taken between two
 * answers of the same part, over the time that really passed: a tab that was hidden, or a page opened half-way, shows no false burst.
 */
export function useBuildProgress(build: () => ScriptBuildView | undefined) {
  const steps = ref<LabBuildStep[]>([])
  const speeds = ref<number[]>([])
  let id = ''
  let lastPart = ''
  let mark: Mark | null = null

  const speed = computed(() => {
    const latest = speeds.value.slice(-SPEEDS_SAID)
    return latest.length ? Math.round(latest.reduce((sum, v) => sum + v, 0) / latest.length) : null
  })
  const quiet = computed(() => {
    const now = build()
    return now?.state === 'building' && (now.idle_seconds ?? 0) >= BUILD_QUIET_SECONDS
  })

  function measure(part: string, tokens: number): void {
    const at = Date.now()
    if (mark?.part !== part || tokens < mark.tokens) {
      mark = { part, tokens, at }
      return
    }
    const gap = at - mark.at
    if (gap < MIN_GAP_MS) return
    speeds.value = [...speeds.value, Math.round(((tokens - mark.tokens) * MS_PER_SECOND) / gap)].slice(-SPEEDS_KEPT)
    mark = { part, tokens, at }
  }

  watch(build, (now) => {
    if (!now) return
    if (now.id !== id) {
      id = now.id
      lastPart = ''
      mark = null
      steps.value = []
      speeds.value = []
    }
    const stage = now.stage ?? 'waiting'
    const attempt = now.try ?? 1
    const part = `${stage}/${attempt}`
    if (part !== lastPart) {
      lastPart = part
      steps.value = [...steps.value, { stage, attempt, at: now.elapsed_seconds }]
    }
    measure(part, now.tokens ?? 0)
  }, { immediate: true })

  return { steps, speeds, speed, quiet }
}
