import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import type { BackupSummary } from '../../../types/storage'

const backup = {
  busy: ref<'download' | 'restore' | null>(null),
  error: ref(''),
  pending: ref<BackupSummary | null>(null),
  loadPending: vi.fn(),
  download: vi.fn(),
  restore: vi.fn(),
  restartNow: vi.fn(),
  cancelPending: vi.fn(),
}
vi.mock('../../../composables/settings/useBackup', () => ({ useBackup: () => backup }))
const confirm = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))

import BackupCard from '../../../components/settings/BackupCard.vue'

const SUMMARY: BackupSummary = { format: 1, created: '2026-12-09T20:15:00Z', version: 'v1', entries: [], files: 3, bytes: 10 }

function mountCard() {
  return mount(BackupCard, { global: { stubs: { Icon: true } } })
}

async function pick(w: ReturnType<typeof mountCard>, file: File) {
  const input = w.get('[data-test="backup-file"]')
  Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
  await input.trigger('change')
  await flushPromises()
}

describe('BackupCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    backup.busy.value = null
    backup.error.value = ''
    backup.pending.value = null
  })

  it('is one line and two actions while nothing waits', () => {
    const w = mountCard()
    expect(backup.loadPending).toHaveBeenCalledTimes(1)
    expect(w.text()).toContain('API keys and sign-in are never in it')
    expect(w.find('[data-test="backup-pending"]').exists()).toBe(false)
    expect(w.find('[data-test="backup-error"]').exists()).toBe(false)
  })

  it('downloads on Download backup', async () => {
    const w = mountCard()
    await w.get('[data-test="backup-download"]').trigger('click')
    expect(backup.download).toHaveBeenCalledTimes(1)
  })

  it('restores a chosen file only after confirmation', async () => {
    const w = mountCard()
    const file = new File(['gz'], 'b.tar.gz')
    confirm.mockResolvedValueOnce(false)
    await pick(w, file)
    expect(backup.restore).not.toHaveBeenCalled()
    confirm.mockResolvedValueOnce(true)
    await pick(w, file)
    expect(confirm).toHaveBeenLastCalledWith(expect.objectContaining({ title: 'Restore from this backup?' }))
    expect(backup.restore).toHaveBeenCalledWith(file)
  })

  it('offers to restart or cancel while a restore waits', async () => {
    backup.pending.value = SUMMARY
    const w = mountCard()
    expect(w.get('[data-test="backup-pending"]').text()).toContain('goes in place at the next restart')
    await w.get('[data-test="backup-restart"]').trigger('click')
    await w.get('[data-test="backup-cancel"]').trigger('click')
    expect(backup.restartNow).toHaveBeenCalledTimes(1)
    expect(backup.cancelPending).toHaveBeenCalledTimes(1)
  })

  it('locks both actions while one runs, and shows a failure', async () => {
    backup.busy.value = 'download'
    backup.error.value = 'The backup could not be made: disk full'
    const w = mountCard()
    expect(w.get('[data-test="backup-download"]').attributes('disabled')).toBeDefined()
    expect(w.get('[data-test="backup-restore"]').attributes('disabled')).toBeDefined()
    expect(w.get('[data-test="backup-error"]').text()).toContain('disk full')
  })
})
