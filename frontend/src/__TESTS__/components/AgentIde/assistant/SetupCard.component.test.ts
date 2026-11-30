import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const service = vi.hoisted(() => ({ previewScope: vi.fn(), scope: vi.fn(), updateScope: vi.fn() }))
vi.mock('../../../../services/netaudit/netauditService', () => ({ NetauditService: service }))

import SetupCard from '../../../../components/AgentIde/assistant/SetupCard.vue'
import type { SetupCard as Card } from '../../../../types/setup'

const card = (target = '10.0.0.0/24'): Card => ({ kind: 'scan_range', target, workspace_id: 'ws', key: 'k', conversationId: 'c' })
const RouterLink = { props: ['to'], template: '<a data-test="setup-settings"><slot /></a>' }

async function mountCard(c: Card) {
  const w = mount(SetupCard, { props: { card: c }, global: { stubs: { RouterLink, Icon: true } } })
  await flushPromises()
  return w
}

describe('SetupCard', () => {
  beforeEach(() => vi.clearAllMocks())

  it('offers the block with what it changes, and an Add button that names the passphrase', async () => {
    service.previewScope.mockResolvedValue({ ranges: ['192.168.1.0/24'], added: [{ cidr: '10.0.0.0/24', hosts: 254 }], widens: true })
    const w = await mountCard(card())
    expect(w.text()).toContain('192.168.1.0/24')
    expect(w.get('[data-test="setup-added-block"]').text()).toContain('10.0.0.0/24')
    expect(w.text()).toContain('254 addresses')
    expect(w.get('[data-test="setup-add"]').text()).toContain('passphrase')
  })

  it('shows the target as text only, never as markup', async () => {
    service.previewScope.mockResolvedValue({ ranges: [], added: [{ cidr: 'x', hosts: 1 }], widens: true })
    const w = await mountCard(card('<img src=x onerror=alert(1)>'))
    expect(w.find('img').exists()).toBe(false)
  })

  it('has no Add button for a block that can never be added', async () => {
    service.previewScope.mockResolvedValue({ ranges: [], added: [], widens: false, refused: 'not private' })
    const w = await mountCard(card('8.8.8.8/32'))
    expect(w.find('[data-test="setup-add"]').exists()).toBe(false)
    expect(w.get('[data-test="setup-refused"]').text()).toContain('not private')
  })

  it('after adding, offers "Scan <block> again" for the composer and does not send it', async () => {
    service.previewScope.mockResolvedValue({ ranges: [], added: [{ cidr: '10.0.0.0/24', hosts: 254 }], widens: true })
    service.scope.mockResolvedValue({ ranges: [] })
    service.updateScope.mockResolvedValue({})
    const w = await mountCard(card())
    await w.get('[data-test="setup-add"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="setup-added"]').text()).toContain('is in your scan ranges')
    await w.get('[data-test="setup-retry"]').trigger('click')
    expect(w.emitted('retry')).toEqual([['Scan 10.0.0.0/24 again']])
  })

  it('says scanning is off when no block was named, with a link to the settings', async () => {
    const w = await mountCard(card(''))
    expect(w.text()).toContain('Scanning is off')
    expect(w.find('[data-test="setup-settings"]').exists()).toBe(true)
    expect(service.previewScope).not.toHaveBeenCalled()
  })

  it('"Not now" asks the chat to drop the card', async () => {
    service.previewScope.mockResolvedValue({ ranges: [], added: [{ cidr: '10.0.0.0/24', hosts: 254 }], widens: true })
    const w = await mountCard(card())
    await w.get('[data-test="setup-dismiss"]').trigger('click')
    expect(w.emitted('dismiss')).toHaveLength(1)
  })
})
