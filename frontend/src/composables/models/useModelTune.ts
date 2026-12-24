import { computed, onMounted, ref } from 'vue'
import { TUNE_POLL_MS } from '../../constants/modelTune'
import { isActiveTune } from '../../domain/modelTune'
import { ModelTuneService } from '../../services/modelTuneService'
import { errorMessage } from '../../utils/errors'
import { usePolling } from '../ui/usePolling'
import type { ModelTuneView, TuneKind } from '../../types/modelTune'

/** The tune of a saved local model: read when the editor opens on it, and again every few seconds while one is under way. */
export function useModelTune(name: string) {
  const view = ref<ModelTuneView | null>(null)
  const loadError = ref('')
  const actionError = ref('')
  const busy = ref(false)
  const active = computed(() => isActiveTune(view.value?.tune))

  async function load() {
    try {
      view.value = await ModelTuneService.tune(name)
      loadError.value = ''
    } catch (e) {
      loadError.value = errorMessage(e)
    }
  }
  async function act(run: () => Promise<unknown>) {
    busy.value = true
    actionError.value = ''
    try {
      await run()
    } catch (e) {
      actionError.value = errorMessage(e)
    } finally {
      await load()
      busy.value = false
    }
  }

  onMounted(load)
  usePolling(() => { if (active.value) void load() }, TUNE_POLL_MS)
  return {
    view, loadError, actionError, busy, active,
    start: (kind: TuneKind, limitMinutes?: number) => act(() => ModelTuneService.startTune(name, kind, limitMinutes)),
    stop: () => act(() => ModelTuneService.stopTune(name)),
  }
}
