import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { flushPromises } from '@vue/test-utils'
import { nextTick } from 'vue'
import WidgetFrame from '../../../components/panels/WidgetFrame.vue'
import { LAB_START_MS } from '../../../constants/lab'
import { FRAME_WORDS, WIDGET_LEFT, WIDGET_RELOAD_MS, WIDGET_SILENT, WIDGET_START_MS, WIDGET_UNCHECKED, WIDGET_WITHHELD } from '../../../constants/widgets'

const verdict = vi.hoisted(() => vi.fn())
vi.mock('../../../services/agents/widgetProbe', () => ({ frameVerdict: verdict }))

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

  it('hands over a library only when this page gave it one', async () => {
    let { post, win } = standIn()
    await say(win, { type: 'widget-ready' })
    expect(post.mock.calls[0][0]).not.toHaveProperty('library')
    w.unmount()
    w = mount(WidgetFrame, { props: { code: '<p>one</p>', title: 'Globe', library: 'lib()' }, attachTo: document.body })
    await nextTick()
    ;({ post, win } = standIn())
    await say(win, { type: 'widget-ready' })
    expect(post.mock.calls[0][0]).toMatchObject({ type: 'widget-show', library: 'lib()' })
    await say(win, { type: 'widget-error', text: 'x is not defined' })
    expect(w.get('[data-test="widget-problem"]').text()).toBe('The experiment reported a problem: x is not defined')
  })

  it('gives a widget back what it saved, and passes on what it saves', async () => {
    await w.setProps({ memory: '{"a":1}' })
    const { post, win } = standIn()
    await say(win, { type: 'widget-ready' })
    expect(post.mock.calls[0][0]).toMatchObject({ type: 'widget-show', memory: '{"a":1}' })
    await say(win, { type: 'widget-memory', text: '{"a":2}' })
    expect(w.emitted('memory')).toEqual([['{"a":2}']])
  })

  it('has the look measured only where it was asked for', async () => {
    const { post, win } = standIn()
    await say(win, { type: 'widget-ready' })
    expect(post.mock.calls[0][0]).not.toHaveProperty('look')
    const before = w.emitted('looks')?.length
    await say(win, { type: 'widget-look', faults: ['cut'] })
    expect(w.emitted('looks')).toHaveLength(before!)
    await w.setProps({ look: true, code: '<p>two</p>' })
    const again = standIn()
    await say(again.win, { type: 'widget-ready' })
    expect(again.post.mock.calls[0][0]).toMatchObject({ look: true })
    await say(again.win, { type: 'widget-look', faults: ['cut'] })
    expect(w.emitted('looks')!.slice(-1)).toEqual([[['cut']]])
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
    expect(w.find('iframe').exists()).toBe(false)
  })

  it('gives an experiment longer to start than a widget, and then takes it away all the same', async () => {
    w.unmount()
    w = mount(WidgetFrame, { props: { code: '<p>one</p>', title: 'Tsunami', library: 'lib()' }, attachTo: document.body })
    await nextTick()
    await vi.advanceTimersByTimeAsync(LAB_START_MS - 1)
    expect(w.find('[data-test="widget-stopped"]').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(1)
    expect(w.get('[data-test="widget-stopped"]').text()).toContain(FRAME_WORDS.experiment.silent)
    expect(w.find('iframe').exists()).toBe(false)
  })

  it('still says what went wrong in one that never showed itself', async () => {
    const { win } = standIn()
    await say(win, { type: 'widget-error', text: 'x is not defined' })
    await vi.advanceTimersByTimeAsync(WIDGET_START_MS)
    expect(w.get('[data-test="widget-stopped"]').text()).toContain(WIDGET_SILENT)
    expect(w.get('[data-test="widget-problem"]').text()).toContain('x is not defined')
  })
})

describe('WidgetFrame with readings', () => {
  const secret = [{ kind: 'number' as const, title: 'CPU', number: 52 }]
  const given = (post: ReturnType<typeof vi.fn>) => post.mock.calls.map((c) => c[0]).filter((m) => m.type === 'widget-readings').map((m) => m.readings)
  async function mountWith(readings?: typeof secret) {
    w = mount(WidgetFrame, { props: { code: '<p>one</p>', title: 'Gauge', readings }, attachTo: document.body })
    await nextTick()
    const stand = standIn()
    await say(stand.win, { type: 'widget-ready' })
    return stand
  }
  beforeEach(() => verdict.mockReset())
  afterEach(() => w.unmount())

  it('sends nothing until the browser was seen to keep the frame closed, then the readings after the code, and each new one', async () => {
    let answer!: (v: string) => void
    verdict.mockReturnValue(new Promise((done) => { answer = done }))
    const { post } = await mountWith(secret)
    expect(post.mock.calls.map((c) => c[0].type)).toEqual(['widget-show'])
    answer('closed')
    await flushPromises()
    expect(given(post)).toEqual([{ CPU: { text: '52', number: 52, unit: '' } }])
    await w.setProps({ readings: [{ ...secret[0]!, number: 53 }] })
    expect(given(post).slice(-1)[0]).toMatchObject({ CPU: { number: 53 } })
    expect(w.find('[data-test="widget-withheld"]').exists()).toBe(false)
  })

  it.each([['open', WIDGET_WITHHELD], ['unknown', WIDGET_UNCHECKED]])('never sends a value when the answer is %s, and says why', async (answer, why) => {
    verdict.mockResolvedValue(answer)
    const { post } = await mountWith(secret)
    await flushPromises()
    await w.setProps({ readings: [{ ...secret[0]!, number: 54 }] })
    await flushPromises()
    expect(given(post).length).toBeGreaterThan(0)
    for (const r of given(post)) expect(r).toEqual({ CPU: { missing: true } })
    expect(w.get('[data-test="widget-withheld"]').text()).toBe(why)
  })

  it('gives the values in an open browser only once the owner allowed it there, and takes them back when that ends', async () => {
    verdict.mockResolvedValue('open')
    const { post } = await mountWith(secret)
    await flushPromises()
    await w.setProps({ allowed: true })
    expect(given(post).slice(-1)[0]).toMatchObject({ CPU: { number: secret[0]!.number } })
    expect(w.find('[data-test="widget-withheld"]').exists()).toBe(false)
    await w.setProps({ allowed: false })
    expect(given(post).slice(-1)[0]).toEqual({ CPU: { missing: true } })
  })

  it('does not take the owner\'s word for a browser that could not be checked', async () => {
    verdict.mockResolvedValue('unknown')
    const { post } = await mountWith(secret)
    await w.setProps({ allowed: true })
    await flushPromises()
    for (const r of given(post)) expect(r).toEqual({ CPU: { missing: true } })
  })

  it('asks again at the next reading when the browser could not be told, and gives them then', async () => {
    verdict.mockResolvedValueOnce('unknown').mockResolvedValue('closed')
    const { post } = await mountWith(secret)
    await flushPromises()
    await w.setProps({ readings: [...secret] })
    await flushPromises()
    expect(given(post).slice(-1)[0]).toMatchObject({ CPU: { number: 52 } })
  })

  it('checks nothing and sends nothing for a widget with none', async () => {
    const { post } = await mountWith()
    await flushPromises()
    expect(verdict).not.toHaveBeenCalled()
    expect(given(post)).toEqual([])
  })

  it('sends made-up values without checking the browser, and none of the owner\'s after them until it was checked', async () => {
    let answer!: (v: string) => void
    verdict.mockReturnValue(new Promise((done) => { answer = done }))
    w = mount(WidgetFrame, { props: { code: '<p>one</p>', title: 'Gauge', sample: true, readings: [{ kind: 'number', title: 'CPU', number: 1 }] }, attachTo: document.body })
    await nextTick()
    const { post, win } = standIn()
    await say(win, { type: 'widget-ready' })
    expect(given(post).slice(-1)[0]).toMatchObject({ CPU: { number: 1 } })
    expect(verdict).not.toHaveBeenCalled()
    const before = given(post).length
    await w.setProps({ sample: false, readings: secret })
    expect(given(post)).toHaveLength(before)
    answer('open')
    await flushPromises()
    expect(given(post).slice(-1)[0]).toEqual({ CPU: { missing: true } })
  })

  it('neither gives a widget with readings anything it saved, nor takes anything from it', async () => {
    verdict.mockResolvedValue('closed')
    w = mount(WidgetFrame, { props: { code: '<p>one</p>', title: 'Gauge', readings: secret, memory: '[1]' }, attachTo: document.body })
    await nextTick()
    const { post, win } = standIn()
    await say(win, { type: 'widget-ready' })
    await say(win, { type: 'widget-memory', text: '[2]' })
    expect(post.mock.calls[0][0]).not.toHaveProperty('memory')
    expect(w.emitted('memory')).toBeUndefined()
  })
})
