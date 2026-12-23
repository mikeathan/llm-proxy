import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { AdminApiService } from '../../../services/admin/adminService'
import type { SavedKeysStatus } from '../../../types/savedKeys'

vi.mock('../../../services/admin/adminService', () => ({
  AdminApiService: { savedKeysStatus: vi.fn(), startSavedKeysAgain: vi.fn(), fetchState: vi.fn() },
}))
const confirm = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
const refresh = vi.fn()
vi.mock('../../../composables/models/useModels', () => ({ useModels: () => ({ refresh }) }))

import SavedKeysCard from '../../../components/settings/SavedKeysCard.vue'

const OK: SavedKeysStatus = {
  state: 'ok',
  key_source: 'file',
  stored: [
    { name: 'connector:mail', provider: false, count: 1 },
    { name: 'modelhub:huggingface', provider: false, count: 1 },
    { name: 'openai', provider: true, count: 2 },
  ],
  set_aside: [],
}

async function mountCard(status: SavedKeysStatus) {
  vi.mocked(AdminApiService.savedKeysStatus).mockResolvedValue(status)
  const w = mount(SavedKeysCard, { global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}

describe('SavedKeysCard', () => {
  beforeEach(() => vi.clearAllMocks())

  it('names what is stored in words and offers no way to empty a store that works', async () => {
    const w = await mountCard(OK)
    expect(w.get('[data-test="saved-keys-stored"]').text()).toBe('Channel: mail, Hugging Face account, openai (2 keys)')
    expect(w.text()).toContain('master.key, in the data folder')
    expect(w.find('[data-test="start-again"]').exists()).toBe(false)
  })

  it.each([
    ['environment', 'The LLM_MASTER_KEY environment variable'],
    ['system', 'Held by systemd, encrypted for this computer'],
    ['elsewhere', 'outside the data folder'],
  ] as const)('says where the master key is: %s', async (key_source, words) => {
    expect((await mountCard({ ...OK, key_source })).text()).toContain(words)
  })

  it('names the command that takes a kept copy when systemd holds the key', async () => {
    const w = await mountCard({ ...OK, state: 'unreadable', key_source: 'system', stored: [] })
    expect(w.text()).toContain('sudo ./setup.sh key')
    expect(w.text()).not.toContain('put it back where it belongs')
  })

  it('says the keys cannot be read, and starts again only after the person agrees', async () => {
    const w = await mountCard({ ...OK, state: 'unreadable', stored: [] })
    expect(w.text()).toContain('Nothing has been deleted')
    expect(w.find('[data-test="saved-keys-stored"]').exists()).toBe(false) // "Nothing yet" would be wrong

    confirm.mockResolvedValue(false)
    await w.get('[data-test="start-again"]').trigger('click')
    await flushPromises()
    expect(AdminApiService.startSavedKeysAgain).not.toHaveBeenCalled()

    confirm.mockResolvedValue(true)
    vi.mocked(AdminApiService.startSavedKeysAgain).mockResolvedValue({ ...OK, stored: [], set_aside: ['secrets.json.unreadable-1'] })
    await w.get('[data-test="start-again"]').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('secrets.json.unreadable-1')
    expect(w.find('[data-test="start-again"]').exists()).toBe(false)
    expect(refresh).toHaveBeenCalled() // so the warning at the top of the page goes away
  })

  it('keeps the warning and shows the cause when starting again fails', async () => {
    const w = await mountCard({ ...OK, state: 'unreadable', stored: [] })
    confirm.mockResolvedValue(true)
    vi.mocked(AdminApiService.startSavedKeysAgain).mockRejectedValue(new Error('disk full'))
    await w.get('[data-test="start-again"]').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('disk full')
    expect(w.find('[data-test="start-again"]').exists()).toBe(true)
  })
})
