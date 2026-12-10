// Words and steps the webhook panel shows for a problem code or a tunnel (see constants/webhookProblems.ts).
export interface WebhookProblem {
  title: string
  why: string
  fix: string
}

export type TunnelProvider = 'cloudflare' | 'tailscale'

export interface TunnelGuide {
  id: TunnelProvider
  name: string
  summary: string
  docs: { label: string; url: string }
  steps: (port: string) => string[]
}
