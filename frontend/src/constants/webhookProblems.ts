// Plain-language words for every webhook problem code the backend reports. The codes are a contract with
// backend/internal/core/tools/notifiers/webhook_diagnosis.go (ClassifyWebhookProblem, CheckWebhookAddress): add a code
// there and its words here together. An unknown code falls back to OTHER and the raw text is shown under "Details".

import type { TunnelGuide, WebhookProblem } from '../types/webhook'

export const WEBHOOK_GUIDE_PATH = 'docs/guides/webhook-tunnels.md'

export const WEBHOOK_PROBLEMS: Record<string, WebhookProblem> = {
  dns: {
    title: 'Telegram cannot find that address',
    why: 'The host name does not resolve on the public internet.',
    fix: 'Check the spelling. For Cloudflare, the DNS record is created by `cloudflared tunnel route dns`; for Tailscale, turn on MagicDNS and HTTPS in the admin console.',
  },
  tls: {
    title: 'The secure connection was refused',
    why: 'Telegram could not verify the certificate for this address.',
    fix: 'Use the https:// address your tunnel gives you, not the app or LAN address. Tailscale Funnel needs HTTPS certificates enabled for the tailnet.',
  },
  timeout: {
    title: 'Nothing answered in time',
    why: 'Telegram reached out but the connection did not complete.',
    fix: 'Make sure the tunnel is running (`cloudflared` or `tailscale funnel`) and that this app is up. Then press Verify.',
  },
  refused: {
    title: 'The connection was refused',
    why: 'Something answered, but nothing is listening for this address.',
    fix: 'The tunnel is probably pointing at the wrong port. It must forward to the port this app listens on.',
  },
  unauthorized: {
    title: 'The webhook secret does not match',
    why: 'The service answered 401: the secret Telegram sends differs from the one saved here.',
    fix: 'Press Register again so Telegram receives the current secret.',
  },
  forbidden: {
    title: 'The request was refused (403)',
    why: 'A firewall, access policy or the tunnel itself blocked the request before the app saw it.',
    fix: 'In Cloudflare, remove any Access policy on the webhook path. Only /api/v1/webhooks/ should be exposed.',
  },
  not_found: {
    title: 'The address was not found (404)',
    why: 'The tunnel answered but does not pass this path to the app, or the connector name differs.',
    fix: 'Check the tunnel forwards /api/v1/webhooks/ and that the connector name matches the end of the address.',
  },
  rate_limited: {
    title: 'Too many requests',
    why: 'The tunnel or this app answered 429.',
    fix: 'Wait a minute and press Verify. Telegram retries by itself.',
  },
  server_error: {
    title: 'The app answered with an error',
    why: 'The request reached a server that returned a 5xx error.',
    fix: 'Check this app\'s log. If the tunnel is the one failing, restart it.',
  },
  origin_down: {
    title: 'The tunnel is up but cannot reach this app',
    why: 'The tunnel answered 502/503/530: its far end could not connect here.',
    fix: 'Start this app, and check the tunnel forwards to its real port (not a stale one).',
  },
  needs_https: {
    title: 'Telegram needs an https:// address',
    why: 'Telegram only delivers messages over HTTPS.',
    fix: 'Put the app behind Cloudflare Tunnel or Tailscale Funnel; both give you an https address. Open the guide below.',
  },
  bad_port: {
    title: 'Telegram cannot use that port',
    why: 'Telegram only delivers to ports 443, 80, 88 and 8443.',
    fix: 'Use one of those ports on the public address. A tunnel on 443 needs no port in the address.',
  },
  unreachable_address: {
    title: 'That address is not reachable from the internet',
    why: 'Telegram\'s servers cannot reach localhost, a LAN address or a .local name.',
    fix: 'Use the public host name of your tunnel, for example one ending in .ts.net or your own domain.',
  },
  bot_token: {
    title: 'Telegram does not accept the bot token',
    why: 'The token is wrong, revoked, or the bot was deleted.',
    fix: 'Save a fresh token from @BotFather in this connector, then Register again.',
  },
  other: {
    title: 'Telegram reported a problem',
    why: 'This is not one of the common cases.',
    fix: 'Read the details below, then check the guide.',
  },
}

export function explainWebhookProblem(code: string | undefined): WebhookProblem | null {
  if (!code) return null
  return WEBHOOK_PROBLEMS[code] ?? WEBHOOK_PROBLEMS.other
}

const TELEGRAM_PORTS = new Set(['443', '80', '88', '8443'])

// The same checks as CheckWebhookAddress on the server (which is the authority); this one only answers while typing.
// Returns '' when fine, or the problem code.
export function webhookAddressProblem(raw: string): string {
  let u: URL
  try {
    u = new URL(raw.trim())
  } catch {
    return 'needs_https'
  }
  if (u.protocol !== 'https:') return 'needs_https'
  if (u.port && !TELEGRAM_PORTS.has(u.port)) return 'bad_port'
  const host = u.hostname.toLowerCase()
  const ip = /^\d+\.\d+\.\d+\.\d+$/.test(host) || host.startsWith('[')
  if (ip || host === 'localhost' || !host.includes('.') || /\.(local|internal|lan)$/.test(host)) return 'unreachable_address'
  return ''
}

export const isQuickTunnel = (raw: string): boolean => /\.trycloudflare\.com(?::|\/|$)/i.test(raw)

// Commands are shown for copying; the guide page repeats them with the caveats. Only the official docs are linked.
export const TUNNEL_GUIDES: TunnelGuide[] = [
  {
    id: 'cloudflare',
    name: 'Cloudflare Tunnel',
    summary: 'Free, needs a domain on Cloudflare. Keeps one address for good.',
    docs: { label: 'Cloudflare Tunnel docs', url: 'https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/' },
    steps: (port) => [
      'cloudflared tunnel login',
      'cloudflared tunnel create my-tunnel',
      'cloudflared tunnel route dns my-tunnel bot.example.com',
      `# ~/.cloudflared/config.yml: expose only the webhook path, everything else gets 404\ntunnel: my-tunnel\ningress:\n  - hostname: bot.example.com\n    path: ^/api/v1/webhooks/\n    service: http://localhost:${port}\n  - service: http_status:404`,
      'sudo cloudflared service install',
    ],
  },
  {
    id: 'tailscale',
    name: 'Tailscale Funnel',
    summary: 'Free, no domain needed. You get a stable name ending in .ts.net.',
    docs: { label: 'Tailscale Funnel docs', url: 'https://tailscale.com/kb/1223/funnel' },
    steps: (port) => [
      '# Admin console: enable MagicDNS and HTTPS certificates, and allow Funnel for this device.',
      `tailscale funnel --bg --set-path=/api/v1/webhooks/ ${port}`,
      'tailscale funnel status   # shows your https://<device>.<tailnet>.ts.net address',
      `# Tailscale's docs do not say whether --set-path strips the prefix. Test it: curl -i -X POST https://<your-address>/api/v1/webhooks/<connector-name> must answer 401 (the app refusing a call without the secret; use the real connector name, an unknown one answers 404). If it answers 404, re-run the command with the target http://127.0.0.1:${port}/api/v1/webhooks/ instead of the port.`,
    ],
  },
]
