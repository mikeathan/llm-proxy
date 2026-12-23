import { onMounted, ref } from 'vue'
import { ModelHubService } from '../../services/modelHubService'
import { asSentence } from '../../domain/modelHub'
import { errorMessage } from '../../utils/errors'
import type { HubAccountStatus } from '../../types/modelHub'

// The connected Hugging Face account, one for the whole app. The token goes to the server once and is never read back.
const account = ref<HubAccountStatus | null>(null)

export function useHubAccount() {
  const saving = ref(false)
  const error = ref('')

  async function run(call: () => Promise<HubAccountStatus>): Promise<boolean> {
    saving.value = true
    error.value = ''
    try {
      account.value = await call()
      return true
    } catch (e) {
      error.value = asSentence(errorMessage(e))
      return false
    } finally {
      saving.value = false
    }
  }

  // Not knowing the account only hides its name; the models that need one say so themselves.
  onMounted(async () => {
    account.value = await ModelHubService.account().catch(() => account.value)
  })

  return {
    account,
    saving,
    error,
    connect: (token: string) => run(() => ModelHubService.connect(token.trim())),
    disconnect: () => run(() => ModelHubService.disconnect()),
  }
}
