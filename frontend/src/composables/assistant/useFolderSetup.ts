import { ref, type Ref } from 'vue'
import { GrantsService } from '../../services/admin/grantsService'
import { isPassphraseRefused } from '../../services/httpClient'
import { errorMessage, PASSPHRASE_NOT_ENTERED } from '../../utils/errors'
import type { FolderGrant, GrantMode } from '../../types/grants'
import type { FolderSetupState } from '../../types/setup'

/**
 * One "let the assistant use this folder" card. The folder is what the server found on disk for the refused call, never the model's
 * words. The card asks the server what granting it would do (a preview that changes nothing) and decides its state from the answer.
 * Adding saves the grants read again just now plus the folder, so a change made in another tab is kept; the server asks for the
 * passphrase because it widens (the app's one confirm dialog), and a cancelled dialog leaves the card offered.
 */
export function useFolderSetup(workspaceId: Readonly<Ref<string>>, folder: Readonly<Ref<string>>, mode: Readonly<Ref<GrantMode>>) {
  const state = ref<FolderSetupState>('loading')
  const message = ref('')
  const busy = ref(false)

  const requested = (grants: FolderGrant[]): FolderGrant[] => [...grants.filter((g) => g.path !== folder.value), { path: folder.value, mode: mode.value }]

  async function load(): Promise<void> {
    state.value = 'loading'
    message.value = ''
    try {
      const now = await GrantsService.get(workspaceId.value)
      const plan = await GrantsService.preview(workspaceId.value, requested(now.grants ?? []))
      const verdict = plan.verdicts.find((v) => v.change !== 'removed' && v.path === folder.value) ?? plan.verdicts.find((v) => v.refused)
      if (verdict?.refused) {
        message.value = verdict.refused
        state.value = 'refused'
      } else {
        // Added or widened is the only change that needs the owner; the same or a narrower request means it is already allowed.
        state.value = plan.widens ? 'offered' : 'added'
      }
    } catch (err) {
      message.value = errorMessage(err, 'What allowing this folder would do could not be loaded.')
      state.value = 'error'
    }
  }

  async function add(): Promise<void> {
    busy.value = true
    message.value = ''
    try {
      const now = await GrantsService.get(workspaceId.value)
      await GrantsService.save(workspaceId.value, requested(now.grants ?? []))
      state.value = 'added'
    } catch (err) {
      message.value = isPassphraseRefused(err) ? PASSPHRASE_NOT_ENTERED : errorMessage(err, 'The folder was not added.')
    } finally {
      busy.value = false
    }
  }

  return { state, message, busy, load, add }
}
