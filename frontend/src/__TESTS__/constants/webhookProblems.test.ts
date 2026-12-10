import { describe, expect, it } from 'vitest'
import { TUNNEL_GUIDES, WEBHOOK_PROBLEMS, explainWebhookProblem, isQuickTunnel, webhookAddressProblem } from '../../constants/webhookProblems'

// The codes the backend can report (notifiers/webhook_diagnosis.go). Every one needs words.
const BACKEND_CODES = [
  'dns', 'tls', 'timeout', 'refused', 'unauthorized', 'forbidden', 'not_found', 'rate_limited', 'server_error',
  'origin_down', 'needs_https', 'bad_port', 'unreachable_address', 'bot_token', 'other',
]

describe('webhook problems', () => {
  it('words every code the backend reports, each with a title, a reason and a fix', () => {
    for (const code of BACKEND_CODES) {
      const p = WEBHOOK_PROBLEMS[code]
      expect(p, code).toBeTruthy()
      expect(p.title && p.why && p.fix, code).toBeTruthy()
    }
  })

  it('answers an unknown code with the general help and no code with nothing', () => {
    expect(explainWebhookProblem('brand_new')).toBe(WEBHOOK_PROBLEMS.other)
    expect(explainWebhookProblem('')).toBeNull()
    expect(explainWebhookProblem(undefined)).toBeNull()
  })

  it('judges an address the way the server does', () => {
    expect(webhookAddressProblem('https://bot.example.com/api/v1/webhooks/x')).toBe('')
    expect(webhookAddressProblem('https://box.tail1.ts.net:8443/x')).toBe('')
    expect(webhookAddressProblem('http://bot.example.com/x')).toBe('needs_https')
    expect(webhookAddressProblem('not a url')).toBe('needs_https')
    expect(webhookAddressProblem('https://bot.example.com:3000/x')).toBe('bad_port')
    for (const bad of ['https://localhost/x', 'https://192.168.1.5/x', 'https://[::1]/x', 'https://vertex.local/x', 'https://myhost/x']) {
      expect(webhookAddressProblem(bad), bad).toBe('unreachable_address')
    }
  })

  it('spots a Cloudflare quick tunnel', () => {
    expect(isQuickTunnel('https://a-b.trycloudflare.com/x')).toBe(true)
    expect(isQuickTunnel('https://bot.example.com/x')).toBe(false)
  })

  it('tells the person to check a tunnel with a POST to the real connector name, the way the route answers (401)', () => {
    const tailscale = TUNNEL_GUIDES.find((g) => g.id === 'tailscale')!.steps('4001').join('\n')
    expect(tailscale).toContain('curl -i -X POST')
    expect(tailscale).toContain('<connector-name>')
  })

  it('fills the real port into each tunnel guide and links only the official docs', () => {
    for (const g of TUNNEL_GUIDES) {
      expect(g.steps('4001').join('\n')).toContain('4001')
      expect(g.steps('4001').join('\n')).toContain('/api/v1/webhooks/')
    }
    const hosts = TUNNEL_GUIDES.map((g) => new URL(g.docs.url).hostname)
    expect(hosts).toEqual(['developers.cloudflare.com', 'tailscale.com'])
  })
})
