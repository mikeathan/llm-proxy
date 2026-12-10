import { ref } from 'vue'
import { AdminApiService } from '../../services/admin/adminService'
import { useRestartBackend } from '../system/useRestartBackend'
import { errorMessage } from '../../utils/errors'
import { isPassphraseRefused } from '../../services/httpClient'
import { downloadBlob } from '../../utils/download'
import { BACKUP_DOWNLOAD_FAILED, BACKUP_PENDING_FAILED, BACKUP_RESTORE_FAILED } from '../../constants/storage'
import type { BackupSummary } from '../../types/storage'

/**
 * Settings · Storage · Backup: download a backup, and restore from one. A restore is two steps on the server: the upload
 * is checked and staged, then a restart puts it in place before anything opens the data. Closing the passphrase dialog
 * is not an error: nothing happened, so nothing is said.
 */
export function useBackup() {
  const { restartAndReload } = useRestartBackend()
  const busy = ref<'download' | 'restore' | null>(null)
  const error = ref('')
  const pending = ref<BackupSummary | null>(null)

  async function loadPending(): Promise<void> {
    try {
      const res = await AdminApiService.pendingRestore()
      pending.value = res.pending && res.backup ? res.backup : null
    } catch {
      pending.value = null // the line is a hint; the card works without it
    }
  }

  async function run(kind: 'download' | 'restore', failed: string, work: () => Promise<void>): Promise<void> {
    busy.value = kind
    error.value = ''
    try {
      await work()
    } catch (e) {
      if (!isPassphraseRefused(e)) error.value = `${failed}: ${errorMessage(e)}`
    } finally {
      busy.value = null
    }
  }

  const download = (): Promise<void> =>
    run('download', BACKUP_DOWNLOAD_FAILED, async () => {
      const file = await AdminApiService.downloadBackup()
      downloadBlob(file.filename, file.blob)
    })

  /** Uploads the file; once the server has checked it, restarts so it goes in place. */
  const restore = (file: File): Promise<void> =>
    run('restore', BACKUP_RESTORE_FAILED, async () => {
      pending.value = await AdminApiService.stageRestore(file)
      await restartAndReload()
    })

  const restartNow = async (): Promise<void> => {
    busy.value = 'restore'
    await restartAndReload()
    busy.value = null
  }

  async function cancelPending(): Promise<void> {
    error.value = ''
    try {
      await AdminApiService.cancelRestore()
      pending.value = null
    } catch (e) {
      error.value = `${BACKUP_PENDING_FAILED}: ${errorMessage(e)}`
    }
  }

  return { busy, error, pending, loadPending, download, restore, restartNow, cancelPending }
}
