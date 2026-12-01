import { ref } from 'vue'
import { NetauditService } from '../../services/netaudit/netauditService'
import { isPassphraseRefused } from '../../services/httpClient'
import { errorMessage, PASSPHRASE_NOT_ENTERED } from '../../utils/errors'
import { SCAN_PROFILES_LOAD_FAILED, SCAN_PROFILES_SAVE_FAILED } from '../../constants/netaudit'
import type { ScanProfile } from '../../types/netaudit'

/** The scan profiles as the settings card shows them. A change answers with the whole list, which replaces the old one. */
export function useScanProfiles() {
  const profiles = ref<ScanProfile[] | null>(null)
  const error = ref('')
  const busy = ref(false)

  async function load(): Promise<void> {
    try {
      profiles.value = await NetauditService.scanProfiles()
      error.value = ''
    } catch (err) {
      error.value = errorMessage(err, SCAN_PROFILES_LOAD_FAILED)
    }
  }

  /** Turning one on asks for the passphrase; a closed dialog leaves it as it was and says so. */
  async function set(profile: string, on: boolean): Promise<void> {
    busy.value = true
    try {
      profiles.value = await NetauditService.setScanProfile(profile, on)
      error.value = ''
    } catch (err) {
      error.value = isPassphraseRefused(err) ? PASSPHRASE_NOT_ENTERED : errorMessage(err, SCAN_PROFILES_SAVE_FAILED)
    } finally {
      busy.value = false
    }
  }

  return { profiles, error, busy, load, set }
}
