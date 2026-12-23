import { onMounted, ref } from 'vue'
import { ModelHubService } from '../../services/modelHubService'
import { asSentence } from '../../domain/modelHub'
import { errorMessage } from '../../utils/errors'
import { useToast } from '../useToast'
import type { DownloadSpeed } from '../../types/modelHub'

/** Whether model downloads leave room for the other devices on the network. Null until it is read, or when the server does not say. */
export function useDownloadSpeed() {
  const speed = ref<DownloadSpeed | null>(null)
  const saving = ref(false)

  onMounted(async () => {
    // Without the setting the downloads still work, so the switch is simply not offered.
    speed.value = await ModelHubService.speed().catch(() => null)
  })

  async function setGentle(gentle: boolean): Promise<void> {
    saving.value = true
    try {
      speed.value = await ModelHubService.setSpeed(gentle)
    } catch (e) {
      useToast().error(asSentence(errorMessage(e)))
    } finally {
      saving.value = false
    }
  }

  return { speed, saving, setGentle }
}
