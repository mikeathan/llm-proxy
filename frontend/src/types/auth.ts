// Sign-in (plan admin-api-authentication): the shapes the /admin/api/auth endpoints return and take.

/** What a script token may do: reach the admin API, or only the model proxy (/v1). */
export type TokenScope = 'admin' | 'inference'

/** What anyone may ask before signing in. */
export interface AuthStatus {
  /** A passphrase exists. Until it does the admin API answers only the sign-in routes, and the app shows only the setup page. */
  set_up: boolean
  /** A setup code was made and has not expired, so the first passphrase can be set here. */
  setup_open: boolean
  /** This browser is signed in. */
  authenticated: boolean
  /** This browser re-entered the passphrase recently enough for the destructive actions. */
  elevated: boolean
  /** The connection is HTTPS. */
  encrypted: boolean
}

/** A browser signed in. The id names it for revoking; it is not the cookie. */
export interface AuthSession {
  id: string
  address?: string
  browser?: string
  created_at: string
  last_seen: string
  current: boolean
}

/** A script token as listed: never its secret. */
export interface AuthToken {
  id: string
  name: string
  scope: TokenScope
  created_at: string
  last_used?: string
}

/** What creating a token answers: the secret, shown once. */
export interface NewAuthToken {
  id: string
  name: string
  scope: TokenScope
  token: string
}

/** One line of the sign-in log. It never holds a secret. */
export interface AuthEvent {
  at: string
  kind: string
  address?: string
  detail?: string
}

/** One thing about the setup that needs attention, with what to do about it. */
export interface ExposureAttention {
  id: string
  text: string
  fix: string
}

/** One connector's registered webhook: the address check ("" = fine, else a webhook problem code), the last call that passed the secret, and the last Verify. */
export interface ExposureWebhook {
  name: string
  address: string
  address_problem?: string
  last_delivery?: string
  verified?: { at: string; code?: string; pending: number; buttons: boolean }
}

/** Where the server listens and what protects it (the Sign-in page's Exposure card). It holds no secret. */
export interface AuthExposure {
  listening: { address: string; /** Other machines can connect. */ network: boolean }
  /** The connection this page came over is HTTPS. */
  encrypted: boolean
  inference_key_required: boolean
  webhooks: { inbound: number; with_secret: number; /** Connectors with a registered address, from what this server knows (no call to Telegram). */ connectors?: ExposureWebhook[] }
  sandbox: { enabled: boolean; /** The file confinement agents run under, or "none". */ filesystem: string }
  attention: ExposureAttention[]
  /** How this very request reached the server, so the page can offer "trust this proxy". */
  connection: ExposureConnection
  /** server.trusted_proxies and server.allowed_hosts as stored. */
  trusted_proxies: string[]
  allowed_hosts: string[]
}

/** What the server saw of the request that asked for the exposure summary. */
export interface ExposureConnection {
  /** The address the connection came from; a proxy on this machine shows as 127.0.0.1. */
  peer: string
  /** What that proxy says the browser used ("https"), or absent when it sent no X-Forwarded-Proto. */
  forwarded_proto?: string
  /** The peer is already in trusted_proxies. */
  peer_trusted: boolean
  /** The name this page was opened under. */
  host: string
  /** That name is in allowed_hosts (an IP address or machine name needs no entry). */
  host_listed: boolean
  /** The peer is on this machine or a private address, says https and is not trusted yet: one click can trust it. */
  can_trust_peer: boolean
  /** The peer is another machine (or a Docker network): the click must confirm its address. */
  peer_remote: boolean
}

/** How long a sign-in lasts: the idle limit in hours and the absolute limit in days, with the defaults and the ceilings. */
export interface SessionLength {
  idle_hours: number
  absolute_days: number
  max_idle_hours: number
  max_absolute_days: number
  default_idle_hours: number
  default_absolute_days: number
}
