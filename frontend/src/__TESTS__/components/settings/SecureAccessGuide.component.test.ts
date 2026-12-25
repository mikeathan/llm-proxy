import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { AuthExposure, ExposureConnection } from '../../../types/auth'

const service = vi.hoisted(() => ({ exposure: vi.fn(), trustProxy: vi.fn(), addAllowedHost: vi.fn() }))
vi.mock('../../../services/auth/authService', () => ({ AuthService: service }))

import SecureAccessGuide from '../../../components/settings/SecureAccessGuide.vue'
import { PROXY_GUIDES } from '../../../constants/proxyGuides'

const conn = (over: Partial<ExposureConnection> = {}): ExposureConnection => ({
  peer: '192.168.1.20', peer_trusted: false, host: '192.168.1.5', host_listed: false, can_trust_peer: false, peer_remote: true, ...over,
})
const exposure = (over: Partial<AuthExposure> = {}): AuthExposure => ({
  listening: { address: '0.0.0.0:4001', network: true }, encrypted: false, inference_key_required: false,
  webhooks: { inbound: 0, with_secret: 0 }, sandbox: { enabled: true, filesystem: 'landlock' }, attention: [],
  connection: conn(), trusted_proxies: [], allowed_hosts: [], ...over,
})

async function show(e: AuthExposure) {
  service.exposure.mockResolvedValue(e)
  const w = mount(SecureAccessGuide, { props: { open: true } })
  await flushPromises()
  return w
}

beforeEach(() => Object.values(service).forEach((f) => f.mockReset()))

describe('SecureAccessGuide', () => {
  it('shows the Caddy steps first, then allow-name, trust and check in one numbered list', async () => {
    const w = await show(exposure())
    expect(w.find('[data-test="proxy-diagram"]').exists()).toBe(false)
    for (const step of ['name', 'trust', 'check']) expect(w.find(`[data-test="proxy-step-${step}"]`).exists()).toBe(true)
    const items = w.get('[data-test="proxy-steps"]').findAll(':scope > li')
    expect(items.length).toBe(w.findAll('[data-test="guide-step"]').length + 3)
    expect(items[items.length - 1]!.text()).toContain(String(items.length))
    expect(w.get('[data-test="proxy-status"]').text()).toContain('not encrypted')
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('reverse_proxy 127.0.0.1')
  })

  it('tells a service operator they can set the allowed name and trusted proxy in the environment instead', async () => {
    const w = await show(exposure({ allowed_hosts: ['llm.home.example'] }))
    const hint = w.get('[data-test="proxy-env-hint"]')
    expect(hint.text()).toContain('LLM_PROXY_ALLOWED_HOSTS=llm.home.example')
    expect(hint.text()).toContain('LLM_PROXY_TRUSTED_PROXIES=127.0.0.1,::1')
    expect(hint.text()).toContain('setup.sh')
    expect(hint.text()).toContain('restart')
    expect(w.get('[data-test="proxy-step-name"]').find('[data-test="proxy-env-hint"]').exists()).toBe(true)
  })

  it('switches guides and fills in the chosen name and this port', async () => {
    const w = await show(exposure({ allowed_hosts: ['llm.home.example'] }))
    const radios = w.findAll('[role="radio"]').filter((r) => PROXY_GUIDES.some((g) => g.name === r.text()))
    expect(radios.map((r) => r.text())).toEqual(PROXY_GUIDES.map((g) => g.name))
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('llm.home.example {')
    await radios.find((r) => r.text() === 'nginx')!.trigger('click')
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('server_name llm.home.example;')
    await radios.find((r) => r.text() === 'Tailscale Serve')!.trigger('click')
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('tailscale serve --bg --https=443')
  })

  it('offers Docker only for the guides that have a Docker way, and keeps the choice', async () => {
    const w = await show(exposure({ allowed_hosts: ['llm.home.example'] }))
    expect(w.find('[data-test="proxy-mode"]').exists()).toBe(true)
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('sudo apt install caddy')
    await w.findAll('[role="radio"]').find((r) => r.text() === 'In Docker')!.trigger('click')
    const text = w.get('[data-test="proxy-steps"]').text()
    expect(text).toContain('docker run -d --name caddy')
    expect(text).toContain('caddy_data:/data')
    expect(text).not.toContain('sudo apt install caddy')
    await w.findAll('[role="radio"]').find((r) => r.text() === 'nginx')!.trigger('click')
    expect(w.find('[data-test="proxy-mode"]').exists()).toBe(false)
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('sudo nginx -t')
  })

  it('the Cloudflare guide puts the login in front before the route, and says a webhook needs its own name without naming a connector', async () => {
    const w = await show(exposure({ allowed_hosts: ['llm.home.example'] }))
    await w.findAll('[role="radio"]').find((r) => r.text() === 'Cloudflare Tunnel + Access')!.trigger('click')
    const titles = w.findAll('[data-test="guide-step"]').map((li) => li.text())
    const at = (needle: string) => titles.findIndex((t) => t.includes(needle))
    expect(at('Create the Access application first')).toBeGreaterThan(-1)
    expect(at('Create the Access application first')).toBeLessThan(at('Add the route to your tunnel'))
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('different subdomain')
    expect(w.get('[data-test="proxy-steps"]').text()).not.toMatch(/telegram/i)
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('hostname: llm.home.example')
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('http_status:404')
    await w.findAll('[role="radio"]').find((r) => r.text() === 'In Docker')!.trigger('click')
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('-e TUNNEL_TOKEN cloudflare/cloudflared:latest tunnel --no-autoupdate run')
    expect(w.get('[data-test="proxy-steps"]').text()).not.toContain('run --token')
    // One line: on a line of its own, read would take the next pasted line as the token.
    expect(w.get('[data-test="proxy-steps"]').text()).toContain('read -rs TUNNEL_TOKEN && export TUNNEL_TOKEN && docker run')
  })

  it('links only to the vendors’ own sites', () => {
    const hosts = new Set([
      'caddyserver.com', 'tailscale.com', 'console.tailscale.com', 'nginx.org', 'certbot.eff.org',
      'developers.cloudflare.com', 'hub.docker.com', 'docs.docker.com',
    ])
    for (const g of PROXY_GUIDES) {
      const links = [...g.docs, ...g.modes.flatMap((m) => g.steps({ host: 'h.example', port: '4001', lan: '192.168.1.5' }, m).flatMap((s) => s.links ?? []))]
      expect(links.length).toBeGreaterThan(0)
      for (const l of links) expect(hosts.has(new URL(l.url).hostname), l.url).toBe(true)
    }
  })

  it('adds a name and re-reads', async () => {
    const w = await show(exposure())
    service.addAllowedHost.mockResolvedValue({ allowed_hosts: ['llm.example.com'] })
    service.exposure.mockResolvedValue(exposure({ allowed_hosts: ['llm.example.com'] }))
    await w.get('input').setValue('llm.example.com')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(service.addAllowedHost).toHaveBeenCalledWith('llm.example.com')
    expect(w.get('[data-test="proxy-hosts"]').text()).toContain('llm.example.com')
    expect(w.emitted('changed')).toHaveLength(1)
  })

  it('shows a refused name and keeps the page', async () => {
    const w = await show(exposure())
    service.addAllowedHost.mockRejectedValue(new Error('this name is the public address of a webhook'))
    await w.get('input').setValue('bot.example.com')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(w.get('[data-test="proxy-action-error"]').text()).toContain('public address of a webhook')
  })

  it('offers one click to trust the proxy a page came through', async () => {
    const w = await show(exposure({ connection: conn({ peer: '127.0.0.1', forwarded_proto: 'https', can_trust_peer: true, peer_remote: false }) }))
    expect(w.get('[data-test="trust-offer"]').text()).toContain('127.0.0.1')
    service.trustProxy.mockResolvedValue(conn())
    service.exposure.mockResolvedValue(exposure({ encrypted: true, trusted_proxies: ['127.0.0.1'], connection: conn({ peer: '127.0.0.1', forwarded_proto: 'https', peer_trusted: true, peer_remote: false }) }))
    await w.get('[data-test="trust-offer"] button').trigger('click')
    await flushPromises()
    expect(service.trustProxy).toHaveBeenCalledTimes(1)
    expect(w.find('[data-test="trust-done"]').exists()).toBe(true)
    expect(w.get('[data-test="proxy-status"]').text()).toContain('encrypted')
    expect(w.find('[data-test="bind-next"]').exists()).toBe(true)
  })

  it('asks to confirm the address of a proxy on another machine and sends it back', async () => {
    const w = await show(exposure({ connection: conn({ peer: '192.168.1.9', forwarded_proto: 'https', can_trust_peer: true, peer_remote: true }) }))
    const offer = w.get('[data-test="trust-offer"]')
    expect(offer.text()).toContain('Is this the machine that runs your proxy?')
    expect(offer.text()).toContain('192.168.1.9')
    service.trustProxy.mockResolvedValue(conn())
    await offer.get('button').trigger('click')
    await flushPromises()
    expect(service.trustProxy).toHaveBeenCalledWith('192.168.1.9')
  })

  it('a proxy on this machine is trusted without sending an address', async () => {
    const w = await show(exposure({ connection: conn({ peer: '127.0.0.1', forwarded_proto: 'https', can_trust_peer: true, peer_remote: false }) }))
    service.trustProxy.mockResolvedValue(conn())
    await w.get('[data-test="trust-offer"] button').trigger('click')
    await flushPromises()
    expect(service.trustProxy).toHaveBeenCalledWith(undefined)
  })

  it('closing the plain port is advised for a local proxy and replaced by a firewall note for a remote one', async () => {
    const trusted = (peer: string, remote: boolean) => exposure({ encrypted: true, trusted_proxies: [peer], connection: conn({ peer, forwarded_proto: 'https', peer_trusted: true, peer_remote: remote }) })
    const local = await show(trusted('127.0.0.1', false))
    expect(local.find('[data-test="bind-next"]').exists()).toBe(true)
    expect(local.find('[data-test="bind-remote"]').exists()).toBe(false)
    const remote = await show(trusted('192.168.1.9', true))
    expect(remote.find('[data-test="bind-next"]').exists()).toBe(false)
    expect(remote.get('[data-test="bind-remote"]').text()).toContain("don't set")
    expect(remote.get('[data-test="bind-remote"]').text()).toContain('192.168.1.9')
  })

  it('says so when the proxy sends no X-Forwarded-Proto, and offers nothing to click', async () => {
    const w = await show(exposure({ connection: conn({ peer: '127.0.0.1' }) }))
    expect(w.get('[data-test="trust-no-header"]').text()).toContain('X-Forwarded-Proto')
    expect(w.find('[data-test="trust-offer"]').exists()).toBe(false)
  })

  it('on a direct visit explains how to reach the proxy instead of offering the button', async () => {
    const w = await show(exposure({ allowed_hosts: ['llm.example.com'] }))
    expect(w.get('[data-test="trust-direct"]').text()).toContain('https://llm.example.com')
    expect(w.find('[data-test="trust-offer"]').exists()).toBe(false)
  })

  it('does not mention any connector by name in any guide', () => {
    for (const g of PROXY_GUIDES) for (const m of g.modes) {
      const text = JSON.stringify([g.tagline, g.suits, g.needs, g.forwardedProto, g.steps({ host: 'h.example', port: '4001', lan: '192.168.1.5' }, m)])
      expect(text, g.id).not.toMatch(/telegram/i)
    }
  })

  it('reads the connection only when opened, and not while closed', async () => {
    service.exposure.mockResolvedValue(exposure())
    const w = mount(SecureAccessGuide, { props: { open: false } })
    await flushPromises()
    expect(service.exposure).not.toHaveBeenCalled()
    await w.setProps({ open: true })
    await flushPromises()
    expect(service.exposure).toHaveBeenCalledTimes(1)
  })

  it('reports a read failure', async () => {
    service.exposure.mockRejectedValue(new Error('down'))
    const w = mount(SecureAccessGuide, { props: { open: true } })
    await flushPromises()
    expect(w.get('[data-test="proxy-error"]').text()).toContain('down')
  })
})
