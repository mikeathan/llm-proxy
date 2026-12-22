import { API_ENDPOINTS } from '../../constants/api'
import { WIDGET_PROBE_MS } from '../../constants/widgets'
import type { FrameVerdict } from '../../types/widgets'

// Does this browser hold a page to an empty Connection-Allowlist (ADR-0160)? A Content-Security-Policy refuses a request but not the lookup of the host it
// names, and a host name can carry a value, so a widget is given readings only where that header closes the lookup too. The header cannot be asked about, so
// it is tried: an empty page of the server's own, with the header, makes one request and one navigation, both to itself. The same page without the header
// does the same. Only "both refused with it, both made without it" counts: a blocked or broken page looks refused as well, and the second page tells.
const TITLE = 'Probe'
const ARRIVED = 'arrived'

interface Tried { ours: boolean; asked: boolean; left: boolean }

const loaded = (f: HTMLIFrameElement) => new Promise<void>((done) => {
  const timer = setTimeout(done, WIDGET_PROBE_MS)
  f.addEventListener('load', () => { clearTimeout(timer); done() }, { once: true })
})

async function tryPage(query: string): Promise<Tried> {
  const f = document.createElement('iframe')
  f.hidden = true
  f.src = `${API_ENDPOINTS.widgetProbe}${query}`
  try {
    const first = loaded(f)
    document.body.append(f)
    await first
    const inside = f.contentDocument
    const win = f.contentWindow as (Window & typeof globalThis) | null
    if (!win || inside?.title !== TITLE) return { ours: false, asked: false, left: false }
    const asked = await win.fetch(API_ENDPOINTS.widgetProbe, { cache: 'no-store' }).then(() => true, () => false)
    // The page itself has to be what navigates, or this page's policy would be the one asked: a link in it, pressed.
    const link = inside.createElement('a')
    link.href = `${API_ENDPOINTS.widgetProbe}?${ARRIVED}`
    inside.body.append(link)
    const next = loaded(f)
    link.click()
    await next
    return { ours: true, asked, left: f.contentDocument?.location.search === `?${ARRIVED}` }
  } catch {
    return { ours: false, asked: false, left: false }
  } finally {
    f.remove()
  }
}

async function look(): Promise<FrameVerdict> {
  const [held, free] = await Promise.all([tryPage(''), tryPage('?open')])
  if (held.asked || held.left) return 'open'
  return held.ours && free.ours && free.asked && free.left ? 'closed' : 'unknown'
}

let answer: Promise<FrameVerdict> | null = null

/** Whether a widget's frame is closed in this browser. Asked once a page load, and again only while it could not be told. */
export function frameVerdict(): Promise<FrameVerdict> {
  if (!answer) {
    const asked = look()
    answer = asked
    void asked.then((v) => { if (v === 'unknown' && answer === asked) answer = null })
  }
  return answer
}
