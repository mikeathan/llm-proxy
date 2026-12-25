import { readFileSync } from 'node:fs'
import type { Page } from '@playwright/test'

// The server's own frame page for the specs that run a model's code: the widgets' and the Lab's. The page and headers are held to the server's by
// TestWidgetFrame_TheBrowserSpecRunsThisPage, so what a spec attacks is what ships.
export const FRAME = JSON.parse(readFileSync(new URL('../fixtures/widget-frame.json', import.meta.url), 'utf8')) as { admin_csp: string; headers: Record<string, string>; body: string; probe: { headers: Record<string, string>; body: string } }
// The same page with its protections taken out, to show that the listener hears each attack when nothing stops it.
export const OPEN_BODY = FRAME.body.replace(/for \(const name of \['RTCPeerConnection'[^{]*\{[^}]*\}[^}]*\}/, '')
const FRAME_SRC = FRAME.admin_csp.split('; ').find((d) => d.startsWith('frame-src'))!

/** The real frame page, and the one directive of the UI's own policy the frame depends on (the dev server's page needs inline scripts, so not the rest). */
export async function serveFrame(page: Page, open = false, ruleKept = true) {
  // The browser check of a widget with readings (services/agents/widgetProbe): the page with the rule, and the same without it. "ruleKept" false is a browser
  // that does not know the rule: it goes through both.
  await page.route('**/admin/api/widgets/probe*', (route) => {
    const { 'Connection-Allowlist': rule, ...rest } = FRAME.probe.headers
    const free = !ruleKept || route.request().url().includes('open')
    return route.fulfill({ status: 200, headers: free ? rest : { ...rest, 'Connection-Allowlist': rule! }, body: FRAME.probe.body })
  })
  await page.route('**/admin/api/widgets/frame', (route) => route.fulfill(open
    ? { status: 200, contentType: 'text/html', body: OPEN_BODY }
    : { status: 200, headers: FRAME.headers, body: FRAME.body }))
  if (open) return
  await page.route((url) => url.pathname.startsWith('/admin/') && !url.pathname.startsWith('/admin/api/'), async (route) => {
    if (route.request().resourceType() !== 'document') return route.fallback()
    const answer = await route.fetch()
    await route.fulfill({ response: answer, headers: { ...answer.headers(), 'content-security-policy': FRAME_SRC } })
  })
}

export const inFrame = (page: Page) => page.frameLocator('[data-test="widget-frame"] iframe')
