import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { AuthExposure } from '../../../types/auth'

const service = vi.hoisted(() => ({ exposure: vi.fn() }))
vi.mock('../../../services/auth/authService', () => ({ AuthService: service }))

import ExposurePanel from '../../../components/settings/ExposurePanel.vue'

const exposure = (over: Partial<AuthExposure> = {}): AuthExposure => ({
  listening: { address: '127.0.0.1:4001', network: false }, encrypted: false, inference_key_required: false,
  webhooks: { inbound: 0, with_secret: 0 }, sandbox: { enabled: true, filesystem: 'landlock' }, attention: [],
  connection: { peer: '192.168.1.20', peer_trusted: false, host: '192.168.1.5', host_listed: false, can_trust_peer: false, peer_remote: true }, trusted_proxies: [], allowed_hosts: [], ...over,
})

async function show(e: AuthExposure) {
  service.exposure.mockResolvedValue(e)
  const w = mount(ExposurePanel)
  await flushPromises()
  return w
}

beforeEach(() => service.exposure.mockReset())

describe('ExposurePanel', () => {
  it('says where the server listens and what protects it, in words', async () => {
    const w = await show(exposure())
    const facts = w.get('[data-test="exposure-facts"]').text()
    expect(facts).toContain('127.0.0.1:4001')
    expect(facts).toContain('this machine only')
    expect(facts).toContain('Not encrypted')
    expect(facts).toContain('Not required: /v1 is open')
    expect(facts).toContain('No connector receives messages')
    expect(facts).toContain('On · files: landlock')
    expect(w.find('[data-test="exposure-ok"]').exists()).toBe(true)
  })

  it('counts webhook secrets of the connectors that receive messages', async () => {
    const w = await show(exposure({ webhooks: { inbound: 2, with_secret: 1 } }))
    expect(w.get('[data-test="exposure-facts"]').text()).toContain('1 of 2 connectors that receive messages')
  })

  it('shows each item that needs attention with what to do about it, and not the all-clear', async () => {
    const w = await show(exposure({
      listening: { address: '0.0.0.0:4001', network: true },
      attention: [{ id: 'unencrypted', text: 'This connection is not encrypted.', fix: 'Put a TLS front end in front.' }],
    }))
    const attention = w.get('[data-test="exposure-attention"]').text()
    expect(attention).toContain('This connection is not encrypted.')
    expect(attention).toContain('Put a TLS front end in front.')
    expect(w.get('[data-test="exposure-facts"]').text()).toContain('other machines can connect')
    expect(w.find('[data-test="exposure-ok"]').exists()).toBe(false)
  })

  it('says when the sandbox is off', async () => {
    const w = await show(exposure({ sandbox: { enabled: false, filesystem: 'none' } }))
    expect(w.get('[data-test="exposure-facts"]').text()).toContain('Off')
  })

  it('reports a failure instead of showing nothing', async () => {
    service.exposure.mockRejectedValueOnce(new Error('boom'))
    const w = mount(ExposurePanel)
    await flushPromises()
    expect(w.get('[data-test="exposure-error"]').text()).toContain('boom')
  })

  it('shows each registered webhook with what the server knows, and says when the address cannot work', async () => {
    const w = await show(exposure({ webhooks: { inbound: 2, with_secret: 2, connectors: [
      { name: 'good', address: 'https://bot.example.com/api/v1/webhooks/good', last_delivery: '2026-12-10T12:00:00Z', verified: { at: '2026-12-10T12:01:00Z', pending: 0, buttons: false } },
      { name: 'lan', address: 'http://192.168.1.5/api/v1/webhooks/lan', address_problem: 'needs_https' },
    ] } }))
    const lines = w.findAll('[data-test="exposure-webhook"]').map((l) => l.text())
    expect(lines[0]).toContain('last message')
    expect(lines[0]).toContain('approval buttons need Register again')
    expect(lines[1]).toContain('Telegram needs an https:// address')
  })

  it('offers the HTTPS guide, and a one-click review when the page came through a proxy that says https', async () => {
    const w = await show(exposure())
    expect(w.get('[data-test="open-https-guide"]').text()).toBe('HTTPS setup help')
    expect(w.find('[data-test="exposure-trust-offer"]').exists()).toBe(false)
    await w.get('[data-test="open-https-guide"]').trigger('click')
    expect(w.emitted('open-guide')).toHaveLength(1)
    const via = await show(exposure({ connection: { peer: '127.0.0.1', peer_trusted: false, host: 'llm.example.com', host_listed: true, can_trust_peer: true, peer_remote: false, forwarded_proto: 'https' } }))
    await via.get('[data-test="exposure-trust-offer"] button').trigger('click')
    expect(via.emitted('open-guide')).toHaveLength(1)
  })
})
