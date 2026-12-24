import { onMounted, ref } from 'vue'
import { ModelTuneService } from '../../services/modelTuneService'
import { errorMessage } from '../../utils/errors'
import type { ModelValues } from '../../types/modelTune'

/** What a saved local model runs with, read once when the editor opens on it. */
export function useModelValues(name: string) {
  const values = ref<ModelValues | null>(null)
  const error = ref('')
  onMounted(async () => {
    try {
      values.value = await ModelTuneService.values(name)
    } catch (e) {
      error.value = errorMessage(e)
    }
  })
  return { values, error }
}
