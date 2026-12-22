import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import WidgetFrame from '../../../components/panels/WidgetFrame.vue'
import { WIDGET_LEFT, WIDGET_RELOAD_MS, WIDGET_SILENT, WIDGET_START_MS } from '../../../constants/widgets'

let w: VueWrapper
const frame = () => w.get('iframe').element as HTMLIFrameElement
// Nothing is loaded into the frame here, so its window is a stand-in that records what it is told.
function standIn() {
  const post = vi.fn()
  const win = { postMessage: post } as unknown as Window
  Object.defineProperty(frame(), 'contentWindow', { value: win, configurable: true })
  return { post, win }
}
async function say(source: unknown, data: unknown) {
  const e = new MessageEvent('message', { data })
  Object.defineProperty(e, 'source', { value: source })
  window.dispatchEvent(e)
  await nextTick()
}
async function mountFrame() {
  w = mount(WidgetFrame, { props: { code: '<p>one</p>', title: 'Calculator' }, attachTo: document.body })
  await nextTick()
}

describe('WidgetFrame', () => {
  beforeEach(async () => { vi.useFakeTimers(); await mountFrame() })
  afterEach(() => { w.unmount(); vi.useRealTimers() })

  it('runs the code in the server frame page with scripts and nothing else allowed', () => {
    expect(frame().getAttribute('sandbox')).toBe('allow-scripts')
    expect(frame().getAttribute('src')).toBe('/admin/api/widgets/frame')
    expect(frame().hasAttribute('srcdoc')).toBe(false)
    expect(w.html()).not.toContain('<p>one</p>')
  })

  it('hands the code over once, when the frame says it is ready', async () => {
    const { post, win } = standIn()
    await say(win, { type: 'widget-ready' })
    await say(win, { type: 'widget-ready' })
    expect(post).toHaveBeenCalledTimes(1)
    expect(post.mock.calls[0][0]).toMatchObject({ type: 'widget-show', code: '<p>one</p>' })
  })

  it('listens to its own frame only', async () => {
    const { post } = standIn()
    await say(window, { type: 'widget-ready' })
    await say(null, { type: 'widget-error', text: 'x' })
    expect(post).not.toHaveBeenCalled()
    expect(w.find('[data-test="widget-problem"]').exists()).toBe(false)
  })

  it('takes the height it is told, within bounds, and shows a problem as text', async () => {
    const { win } = standIn()
    await say(win, { type: 'widget-height', height: 99999 })
    expect(frame().style.height).toBe('800px')
    await say(win, { type: 'widget-error', text: '<b>boom</b>' })
    expect(w.get('[data-test="widget-problem"]').text()).toContain('<b>boom</b>')
    expect(w.find('[data-test="widget-problem"] b').exists()).toBe(false)
  })

  const load = () => w.get('iframe').trigger('load')
  it('starts a frame again that was loaded a second time, as a moved one is, each time it is moved', async () => {
    for (let i = 0; i < 3; i++) {
      await load()
      const first = frame()
      await load()
      expect(frame(), 'a new frame').not.toBe(first)
      await vi.advanceTimersByTimeAsync(WIDGET_RELOAD_MS)
    }
    expect(w.find('[data-test="widget-stopped"]').exists()).toBe(false)
  })

  it('takes the frame away when it loads something else again at once, and can start again', async () => {
    for (let i = 0; i < 4; i++) await load()
    expect(w.find('iframe').exists()).toBe(false)
    expect(w.get('[data-test="widget-stopped"]').text()).toContain(WIDGET_LEFT)
    await w.get('[data-test="widget-start-again"]').trigger('click')
    expect(w.find('iframe').exists()).toBe(true)
  })

  it('says so when nothing appears in time, and not once it has', async () => {
    const { win } = standIn()
    await say(win, { type: 'widget-height', height: 50 })
    await vi.advanceTimersByTimeAsync(WIDGET_START_MS)
    expect(w.find('[data-test="widget-stopped"]').exists()).toBe(false)
    await w.setProps({ code: '<p>two</p>' })
    await vi.advanceTimersByTimeAsync(WIDGET_START_MS)
    expect(w.get('[data-test="widget-stopped"]').text()).toContain(WIDGET_SILENT)
  })
})
