import { ref } from 'vue'
import { AdminApiService } from '../../services/admin/adminService'
import { isPassphraseRefused } from '../../services/httpClient'
import { errorMessage } from '../../utils/errors'
import type { SavedKeysStatus } from '../../types/savedKeys'

/** Settings · Security · Saved keys: whether the stored keys can be read, and starting again when they cannot. */
export function useSavedKeys() {
  const status = ref<SavedKeysStatus | null>(null)
  const error = ref('')
  const busy = ref(false)

  async function run(failed: string, work: () => Promise<SavedKeysStatus>): Promise<boolean> {
    busy.value = true
    error.value = ''
    try {
      status.value = await work()
      return true
    } catch (e) {
      // Closing the passphrase dialog is not an error: nothing happened.
      if (!isPassphraseRefused(e)) error.value = `${failed}: ${errorMessage(e)}`
      return false
    } finally {
      busy.value = false
    }
  }

  const load = () => run('Could not check the saved keys', () => AdminApiService.savedKeysStatus())
  const startAgain = () => run('Could not start again', () => AdminApiService.startSavedKeysAgain())

  return { status, error, busy, load, startAgain }
}
