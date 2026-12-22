import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { WIDGET_PROBE_MS } from '../../../constants/widgets'

// The two pages stand in for the server's: what each does when it asks and when it leaves is what a browser would show. (The real thing, in a real browser,
// is in e2e/widgets.visual.spec.ts.)
interface Page { title?: string; asked?: boolean; left?: boolean; loads?: boolean }
let pages: { held: Page; free: Page }
let made: HTMLIFrameElement[]

function standIn(f: HTMLIFrameElement) {
  const page = f.src.includes('?open') ? pages.free : pages.held
  made.push(f)
  if (page.loads === false) return
  const press = () => {
    shown = page.left ? { location: { search: '?arrived' } } : null
    setTimeout(() => f.dispatchEvent(new Event('load')))
  }
  const doc = { title: page.title ?? 'Probe', createElement: () => ({ href: '', click: press }), body: { append: () => {} } }
  let shown: unknown = doc
  Object.defineProperty(f, 'contentDocument', { get: () => shown, configurable: true })
  Object.defineProperty(f, 'contentWindow', { value: { fetch: () => (page.asked ? Promise.resolve({}) : Promise.reject(new TypeError('refused'))) }, configurable: true })
  setTimeout(() => f.dispatchEvent(new Event('load')))
}
async function verdict() {
  const { frameVerdict } = await import('../../../services/agents/widgetProbe')
  const answer = frameVerdict()
  await vi.advanceTimersByTimeAsync(WIDGET_PROBE_MS * 2 + 10)
  return answer
}
const goes: Page = { asked: true, left: true }
const refused: Page = { asked: false, left: false }

describe('frameVerdict', () => {
  beforeEach(() => {
    vi.resetModules()
    vi.useFakeTimers()
    made = []
    vi.spyOn(document.body, 'append').mockImplementation((...nodes) => {
      for (const n of nodes) if (n instanceof HTMLIFrameElement) standIn(n)
    })
  })
  afterEach(() => { vi.restoreAllMocks(); vi.useRealTimers() })

  it.each<[string, Page, Page, string]>([
    ['refuses both, and the page without the rule does both', refused, goes, 'closed'],
    ['does both all the same', goes, goes, 'open'],
    ['refuses the request but not the navigation', { asked: false, left: true }, goes, 'open'],
    ['refuses the navigation but not the request', { asked: true, left: false }, goes, 'open'],
    ['refuses both, but so does the page without the rule', refused, refused, 'unknown'],
    ['refuses both, and the other page cannot ask', refused, { asked: false, left: true }, 'unknown'],
    ['refuses both, and the other page cannot leave', refused, { asked: true, left: false }, 'unknown'],
    ['is another page (signed out)', { ...goes, title: '' }, goes, 'unknown'],
    ['never loads', { loads: false }, goes, 'unknown'],
  ])('a page with the rule that %s', async (_, held, free, want) => {
    pages = { held, free }
    expect(await verdict()).toBe(want)
  })

  it('asks once a page load, and again only when it could not be told', async () => {
    pages = { held: refused, free: refused }
    await verdict()
    pages = { held: refused, free: goes }
    expect(await verdict()).toBe('closed')
    await verdict()
    expect(made).toHaveLength(4)
  })
})
