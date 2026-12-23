import { ref, watch, type Ref } from 'vue'
import { DispatcherService } from '../../services/automation/dispatcherService'
import { errorMessage } from '../../utils/errors'
import type { AutomationRun } from '../../types/dispatcher'

const READ_FAILED = 'The run could not be read.'

/**
 * The run that is open, whole. The lists carry no output and no event log (they are nearly all of the bytes, and the lists are read every
 * few seconds), so the one run that is opened is read by itself. A reply for a run that is no longer open is dropped.
 */
export function useWholeRun(open: () => { id: string; workspace?: string } | null): { whole: Ref<AutomationRun | null>; error: Ref<string>; reload: () => Promise<void> } {
  const whole = ref<AutomationRun | null>(null)
  const error = ref('')
  const key = () => {
    const run = open()
    return run ? `${run.workspace ?? ''}/${run.id}` : ''
  }

  async function reload(): Promise<void> {
    const run = open()
    const mine = key()
    whole.value = null
    error.value = ''
    if (!run?.id) return
    try {
      const read = await DispatcherService.getActivityRun(run.id, run.workspace)
      if (key() === mine) whole.value = read
    } catch (e) {
      if (key() === mine) error.value = errorMessage(e, READ_FAILED)
    }
  }

  watch(key, () => void reload(), { immediate: true })
  return { whole, error, reload }
}
