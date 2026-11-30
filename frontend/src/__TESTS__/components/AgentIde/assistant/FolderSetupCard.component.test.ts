import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const service = vi.hoisted(() => ({ get: vi.fn(), preview: vi.fn(), save: vi.fn() }))
vi.mock('../../../../services/admin/grantsService', () => ({ GrantsService: service }))

import FolderSetupCard from '../../../../components/AgentIde/assistant/FolderSetupCard.vue'
import type { SetupCard as Card } from '../../../../types/setup'

const card = (target = '/data/a', mode: 'read' | 'write' = 'read'): Card => ({ kind: 'folder', target, mode, workspace_id: 'ws', key: 'k', conversationId: 'c' })
const offered = () => {
  service.get.mockResolvedValue({ grants: [], platform: '' })
  service.preview.mockResolvedValue({ verdicts: [{ path: '/data/a', mode: 'read', change: 'added' }], widens: true, refused: false })
}

async function mountCard(c: Card) {
  const w = mount(FolderSetupCard, { props: { card: c }, global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}

describe('FolderSetupCard', () => {
  beforeEach(() => vi.clearAllMocks())

  it('shows the exact folder, what the assistant may do, and a button that names the passphrase', async () => {
    offered()
    const w = await mountCard(card())
    expect(w.get('[data-test="setup-folder"]').text()).toBe('/data/a')
    expect(w.get('[data-test="setup-mode"]').text()).toContain('read files in')
    expect(w.get('[data-test="setup-mode"]').text()).not.toContain('change')
    expect(w.get('[data-test="setup-add"]').text()).toContain('passphrase')
  })

  it('says change when the refused call was a write', async () => {
    offered()
    const w = await mountCard(card('/data/a', 'write'))
    expect(w.get('[data-test="setup-mode"]').text()).toContain('change files in')
  })

  it('shows the folder as text only, never as markup', async () => {
    offered()
    const w = await mountCard(card('<img src=x onerror=alert(1)>'))
    expect(w.find('img').exists()).toBe(false)
  })

  it('has no Allow button for a folder that can never be granted', async () => {
    service.get.mockResolvedValue({ grants: [], platform: '' })
    service.preview.mockResolvedValue({ verdicts: [{ path: '/data/a', mode: 'read', change: 'added', refused: 'it holds keys' }], widens: true, refused: true })
    const w = await mountCard(card())
    expect(w.find('[data-test="setup-add"]').exists()).toBe(false)
    expect(w.get('[data-test="setup-refused"]').text()).toContain('it holds keys')
  })

  it('after allowing, offers a line for the composer and does not send it', async () => {
    offered()
    service.save.mockResolvedValue({ grants: [], platform: '' })
    const w = await mountCard(card())
    await w.get('[data-test="setup-add"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="setup-added"]').text()).toContain('/data/a')
    await w.get('[data-test="setup-retry"]').trigger('click')
    expect(w.emitted('retry')).toHaveLength(1)
    expect(String(w.emitted('retry')?.[0]?.[0])).toContain('/data/a')
  })

  it('"Not now" asks the chat to drop the card', async () => {
    offered()
    const w = await mountCard(card())
    await w.get('[data-test="setup-dismiss"]').trigger('click')
    expect(w.emitted('dismiss')).toHaveLength(1)
  })
})
