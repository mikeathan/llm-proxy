import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Sign-in at both widths: the login and setup pages, the "not set up" banner, and Settings · Sign-in. Nothing may scroll
// sideways and the buttons are comfortable touch targets. The screenshots are for looking at; they are not compared.
const SIGNED_OUT = { set_up: true, setup_open: false, authenticated: false, elevated: false, encrypted: false }
const NOT_SET_UP = { set_up: false, setup_open: false, authenticated: false, elevated: false, encrypted: false }
const SETUP_OPEN = { ...NOT_SET_UP, setup_open: true }
const SIGNED_IN = { set_up: true, setup_open: false, authenticated: true, elevated: false, encrypted: true }

const sessions = [
  { id: 'me', browser: 'Firefox on Mac', address: '192.168.50.20', created_at: '2026-10-29T08:00:00Z', last_seen: '2026-10-29T09:00:00Z', current: true },
  { id: 'phone', browser: 'Safari on iPhone', address: '192.168.50.31', created_at: '2026-10-28T08:00:00Z', last_seen: '2026-10-29T07:00:00Z', current: false },
]
const tokens = [
  { id: 't1', name: 'eval scripts', scope: 'admin', created_at: '2026-10-28T10:00:00Z', last_used: '2026-10-29T08:30:00Z' },
  { id: 't2', name: 'the Mac', scope: 'inference', created_at: '2026-10-27T10:00:00Z' },
]
const events = [
  { at: '2026-10-29T08:00:00Z', kind: 'login', address: '192.168.50.20' },
  { at: '2026-10-29T08:05:00Z', kind: 'login_failed', address: '192.168.50.99' },
]

const exposure = {
  listening: { address: '0.0.0.0:4001', network: true }, encrypted: false, inference_key_required: false,
  webhooks: { inbound: 2, with_secret: 1 }, sandbox: { enabled: true, filesystem: 'landlock' },
  attention: [
    { id: 'unencrypted', text: 'This connection is not encrypted: your passphrase and session can be read by others on the network.', fix: 'Put a TLS front end (Caddy, nginx, Tailscale) in front and list it in server.trusted_proxies, or set server.bind to 127.0.0.1.' },
    { id: 'webhook_no_secret', text: 'A connector that receives messages has no webhook secret, so the server refuses its messages.', fix: 'Open Settings, Communication, and create a secret for it, then register the webhook again.' },
  ],
  connection: { peer: '192.168.50.20', peer_trusted: false, host: '192.168.50.5', host_listed: false, can_trust_peer: false, peer_remote: true },
  trusted_proxies: [], allowed_hosts: [],
}
// The same page opened through a proxy on this machine that says https: the one-click "Trust this proxy" is offered.
const exposureViaProxy = {
  ...exposure,
  connection: { peer: '127.0.0.1', forwarded_proto: 'https', peer_trusted: false, host: 'llm.example.com', host_listed: true, can_trust_peer: true, peer_remote: false },
  allowed_hosts: ['llm.example.com'],
}
const sessionLength = { idle_hours: 24, absolute_days: 14, max_idle_hours: 720, max_absolute_days: 90, default_idle_hours: 24, default_absolute_days: 14 }

async function open(page: Page, path: string, status: object, extra: Record<string, unknown> = {}) {
  await mockAdminApi(page, { answers: { '/auth/status': status, ...extra } })
  await page.goto(path)
}

test('the login page fits the screen, and a signed-out visit lands on it', async ({ page }, testInfo) => {
  await open(page, 'overview', SIGNED_OUT)
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await expect(page).toHaveURL(/\/login\?next=/)
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') {
    const button = await page.getByRole('button', { name: 'Sign in' }).boundingBox()
    expect(button?.height).toBeGreaterThanOrEqual(44)
  }
  await lookAt(page, testInfo, 'login.png', true)
})

test('the setup page fits the screen', async ({ page }, testInfo) => {
  await open(page, 'setup', SETUP_OPEN)
  await expect(page.getByRole('heading', { name: 'Set up sign-in' })).toBeVisible()
  await page.getByLabel('New passphrase').fill('short')
  await expect(page.getByText('Use at least 12 characters.')).toBeVisible()
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') {
    const button = await page.getByRole('button', { name: 'Set up sign-in' }).boundingBox()
    expect(button?.height).toBeGreaterThanOrEqual(44)
  }
  await lookAt(page, testInfo, 'setup.png', true)
})

test('while sign-in is not set up, every page is the setup page', async ({ page }, testInfo) => {
  await open(page, 'overview', NOT_SET_UP)
  await expect(page).toHaveURL(/\/setup$/)
  await expect(page.getByRole('heading', { name: 'Set up sign-in' })).toBeVisible()
  await expect(page.getByText('auth setup-code')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'not-set-up.png', true)
})

test('Settings · Sign-in lists sessions and script tokens and fits the screen', async ({ page }, testInfo) => {
  await open(page, 'settings/sign-in', SIGNED_IN, { '/auth/sessions': sessions, '/auth/tokens': tokens, '/auth/events': events, '/auth/exposure': exposure, '/auth/session-length': sessionLength })
  await expect(page.getByRole('heading', { name: 'Where you are signed in' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Exposure' })).toBeVisible()
  await expect(page.getByText('This connection is not encrypted')).toBeVisible()
  await expect(page.getByText('1 of 2 connectors that receive messages')).toBeVisible()
  await expect(page.getByLabel('Signed out after idle (hours)')).toHaveValue('24')
  await expect(page.getByText('this one')).toBeVisible()
  await expect(page.getByText('eval scripts')).toBeVisible()
  await expect(page.getByText('A wrong passphrase was tried')).toBeVisible()
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') {
    for (const name of ['Sign out', 'Make token', 'Change passphrase']) {
      const box = await page.getByRole('button', { name }).first().boundingBox()
      expect(box?.height, name).toBeGreaterThanOrEqual(44)
    }
  }
  await lookAt(page, testInfo, 'sign-in-settings.png', true)
})

const signInAnswers = { '/auth/sessions': sessions, '/auth/tokens': tokens, '/auth/events': events, '/auth/session-length': sessionLength }

const openGuide = async (page: Page) => {
  await page.getByRole('button', { name: 'HTTPS setup help' }).click()
  const panel = page.locator('[data-test="proxy-setup"]')
  await expect(panel).toBeVisible()
  return panel
}

test('Settings · Sign-in · the HTTPS guide is a side guide, not part of the page, and fits the screen', async ({ page }, testInfo) => {
  await open(page, 'settings/sign-in', SIGNED_IN, { ...signInAnswers, '/auth/exposure': exposure })
  await expect(page.locator('[data-test="proxy-setup"]')).toHaveCount(0)
  const panel = await openGuide(page)
  await expect(page.getByRole('dialog', { name: 'Set up HTTPS' })).toBeVisible()
  await expect(panel.locator('[data-test="proxy-steps"]')).toContainText('reverse_proxy 127.0.0.1')
  for (const n of ['Allow the proxy’s name', 'Trust the proxy', 'Check']) await expect(panel.getByText(n, { exact: true })).toBeVisible()
  await panel.getByRole('radio', { name: 'Tailscale Serve' }).click()
  await expect(panel.locator('[data-test="proxy-steps"]')).toContainText('tailscale serve --bg --https=443')
  await panel.getByRole('radio', { name: 'nginx' }).click()
  await expect(panel.locator('[data-test="proxy-steps"]')).toContainText('proxy_set_header X-Forwarded-Proto')
  await expect(panel.locator('[data-test="trust-direct"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') {
    for (const name of ['Allow name', 'Check again']) {
      const box = await panel.getByRole('button', { name }).first().boundingBox()
      expect(box?.height, name).toBeGreaterThanOrEqual(44)
    }
  }
  await lookAt(page, testInfo, 'sign-in-secure-access.png', true)
})

test('The page offers to review and trust a proxy it came through, and the guide finishes it', async ({ page }, testInfo) => {
  await open(page, 'settings/sign-in', SIGNED_IN, { ...signInAnswers, '/auth/exposure': exposureViaProxy })
  const callout = page.locator('[data-test="exposure-trust-offer"]')
  await expect(callout).toBeVisible()
  await callout.getByRole('button', { name: 'Review and trust' }).click()
  const offer = page.locator('[data-test="trust-offer"]')
  await expect(offer).toContainText('127.0.0.1')
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') {
    const box = await offer.getByRole('button', { name: 'Trust this proxy' }).boundingBox()
    expect(box?.height).toBeGreaterThanOrEqual(44)
  }
  await offer.scrollIntoViewIfNeeded()
  await lookAt(page, testInfo, 'sign-in-trust-proxy.png', true)
})

test('HTTPS guide: the Cloudflare steps and a remote proxy confirmation fit the screen', async ({ page }, testInfo) => {
  const viaCloudflared = { ...exposure, allowed_hosts: ['llm.example.com'], connection: { peer: '192.168.50.9', forwarded_proto: 'https', peer_trusted: false, host: 'llm.example.com', host_listed: true, can_trust_peer: true, peer_remote: true } }
  await open(page, 'settings/sign-in', SIGNED_IN, { ...signInAnswers, '/auth/exposure': viaCloudflared })
  const panel = await openGuide(page)
  await panel.getByRole('radio', { name: 'Cloudflare Tunnel + Access' }).click()
  await expect(panel.locator('[data-test="proxy-steps"]')).toContainText('Create the Access application first')
  await panel.getByRole('radio', { name: 'In Docker' }).click()
  await expect(panel.locator('[data-test="proxy-steps"]')).toContainText('cloudflare/cloudflared:latest')
  await expect(panel.locator('[data-test="trust-offer"]')).toContainText('192.168.50.9')
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') {
    const box = await panel.getByRole('button', { name: 'Yes, trust 192.168.50.9' }).boundingBox()
    expect(box?.height).toBeGreaterThanOrEqual(44)
  }
  await lookAt(page, testInfo, 'sign-in-cloudflare.png', true)
})

// The app mounts on the sign-in page, where its start-up reads (models, workspaces, stacks) are refused. Signing in must read them again, or the page
// stays on its placeholder until a refresh (found 2026-12-15).
test('signing in loads the page without a refresh', async ({ page }) => {
  let signedIn = false
  await mockAdminApi(page, { answers: { '/dashboard': { boards: [{ id: 'home', name: 'Home', cards: [] }] } } })
  await page.route('**/admin/api/**', async (route) => {
    const path = new URL(route.request().url()).pathname
    if (path.endsWith('/auth/login')) {
      signedIn = true
      return route.fulfill({ json: {} })
    }
    if (path.endsWith('/auth/status')) return route.fulfill({ json: { ...SIGNED_OUT, authenticated: signedIn } })
    if (!signedIn) return route.fulfill({ status: 401, json: { error: 'sign in' } })
    return route.fallback()
  })
  await page.goto('login')
  await page.getByLabel('Passphrase').fill('a long enough passphrase')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
  await expect(page.locator('[data-test="page-loading"]')).toHaveCount(0)
})
