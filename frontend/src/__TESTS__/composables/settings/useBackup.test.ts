import { beforeEach, describe, expect, it, vi } from 'vitest'
import { HttpError } from '../../../services/httpClient'

vi.mock('../../../services/admin/adminService', () => ({
  AdminApiService: { downloadBackup: vi.fn(), stageRestore: vi.fn(), pendingRestore: vi.fn(), cancelRestore: vi.fn() },
}))
const restart = { restartAndReload: vi.fn() }
vi.mock('../../../composables/system/useRestartBackend', () => ({ useRestartBackend: () => restart }))
const download = vi.fn()
vi.mock('../../../utils/download', () => ({ downloadBlob: (...a: unknown[]) => download(...a) }))

import { AdminApiService } from '../../../services/admin/adminService'
import { useBackup } from '../../../composables/settings/useBackup'
import type { BackupSummary } from '../../../types/storage'

const SUMMARY: BackupSummary = { format: 1, created: '2026-12-09T20:15:00Z', version: 'v0.198.0', entries: ['settings.yml'], files: 1, bytes: 10 }
const refused = () => new HttpError('reauth_required', '', 403)

describe('useBackup', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    restart.restartAndReload.mockResolvedValue(true)
  })

  it('saves the downloaded backup under the server\'s name', async () => {
    const blob = new Blob(['gz'])
    vi.mocked(AdminApiService.downloadBackup).mockResolvedValue({ blob, filename: 'b.tar.gz' })
    const b = useBackup()
    await b.download()
    expect(download).toHaveBeenCalledWith('b.tar.gz', blob)
    expect(b.busy.value).toBeNull()
    expect(b.error.value).toBe('')
  })

  it('stages a restore, then restarts so it goes in place', async () => {
    vi.mocked(AdminApiService.stageRestore).mockResolvedValue(SUMMARY)
    const b = useBackup()
    const file = new File(['gz'], 'b.tar.gz')
    await b.restore(file)
    expect(AdminApiService.stageRestore).toHaveBeenCalledWith(file)
    expect(restart.restartAndReload).toHaveBeenCalledTimes(1)
    expect(b.pending.value).toEqual(SUMMARY)
  })

  it('says why a backup was refused, and does not restart', async () => {
    vi.mocked(AdminApiService.stageRestore).mockRejectedValue(new HttpError('the file is not a backup of this service', '', 400))
    const b = useBackup()
    await b.restore(new File(['x'], 'x.gz'))
    expect(b.error.value).toContain('the file is not a backup of this service')
    expect(restart.restartAndReload).not.toHaveBeenCalled()
  })

  it('says nothing when the passphrase dialog was closed', async () => {
    vi.mocked(AdminApiService.downloadBackup).mockRejectedValue(refused())
    const b = useBackup()
    await b.download()
    expect(b.error.value).toBe('')
  })

  it('reads a waiting restore and cancels it', async () => {
    vi.mocked(AdminApiService.pendingRestore).mockResolvedValue({ pending: true, backup: SUMMARY })
    vi.mocked(AdminApiService.cancelRestore).mockResolvedValue()
    const b = useBackup()
    await b.loadPending()
    expect(b.pending.value).toEqual(SUMMARY)
    await b.cancelPending()
    expect(b.pending.value).toBeNull()
  })

  it('treats an unreadable waiting state as none', async () => {
    vi.mocked(AdminApiService.pendingRestore).mockRejectedValue(new Error('down'))
    const b = useBackup()
    await b.loadPending()
    expect(b.pending.value).toBeNull()
    expect(b.error.value).toBe('')
  })
})
