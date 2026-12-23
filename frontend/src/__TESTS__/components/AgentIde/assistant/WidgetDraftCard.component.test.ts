import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import WidgetDraftCard from '../../../../components/AgentIde/assistant/WidgetDraftCard.vue'
import { HttpError } from '../../../../services/httpClient'
import { useAgentsRefresh } from '../../../../composables/agents/useAgentsRefresh'
import { isBuilding } from '../../../../utils/assistant/buildingSessions'
import type { WidgetDraftCard as Card } from '../../../../types/widgets'

const scripts = vi.hoisted(() => ({ list: vi.fn(), build: vi.fn(), cancel: vi.fn() }))
vi.mock('../../../../services/agents/scriptsService', () => ({ ScriptsService: scripts }))
const widgets = vi.hoisted(() => ({ code: vi.fn(), save: vi.fn(), saveWithReadings: vi.fn(), change: vi.fn(), retry: vi.fn() }))
vi.mock('../../../../services/agents/widgetsService', () => ({ WidgetsService: widgets }))
const panels = vi.hoisted(() => ({ preview: vi.fn() }))
vi.mock('../../../../services/agents/panelsService', () => ({ PanelsService: panels }))
const place = vi.hoisted(() => vi.fn())
vi.mock('../../../../composables/panels/usePanelDraftActions', () => ({ placeOnHome: place }))
const readPanels = vi.hoisted(() => vi.fn())
vi.mock('../../../../composables/panels/usePanelCards', () => ({ usePanelCards: () => ({ load: readPanels }) }))
const push = vi.hoisted(() => vi.fn())
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))

const card = (over: Partial<Card> = {}): Card => ({ key: 'a|ws|b1', conversationId: 'a', workspace_id: 'ws', build: 'b1', title: 'Calculator', request: 'a calculator', ...over })
const ready = { id: 'b1', kind: 'widget', state: 'ready', request: 'a calculator', elapsed_seconds: 60, code: '<script>1</script>' }
const panel = { id: 'calculator', title: 'Calculator', widget: 'ab', pieces: [] }
const missing = () => new HttpError('no such build', '', 404)

async function mountCard(c: Card = card()) {
  const w = mount(WidgetDraftCard, { props: { card: c }, global: { stubs: { Icon: true, WidgetFrame: { name: 'WidgetFrame', props: ['code', 'readings', 'sample'], emits: ['fault'], template: '<i data-test="frame" :data-readings="JSON.stringify(readings)">{{ code }}</i>' } } } })
  await flushPromises()
  return w
}

describe('WidgetDraftCard', () => {
  beforeEach(() => { vi.resetAllMocks(); place.mockResolvedValue(undefined); vi.useFakeTimers() })
  afterEach(() => vi.useRealTimers())

  it('follows the build, marks its chat as building, and stops asking when it is ready', async () => {
    scripts.build.mockResolvedValueOnce({ id: 'b1', state: 'building', stage: 'writing', request: 'x', elapsed_seconds: 65 }).mockResolvedValue(ready)
    const w = await mountCard()
    expect(w.get('[data-test="widget-draft-progress"]').text()).toContain('The model is writing it · 1:05')
    expect(isBuilding('a')).toBe(true)
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    expect(w.get('[data-test="frame"]').text()).toBe('<script>1</script>')
    expect(isBuilding('a')).toBe(false)
    const asked = scripts.build.mock.calls.length
    await vi.advanceTimersByTimeAsync(20000)
    expect(scripts.build).toHaveBeenCalledTimes(asked)
  })

  it('leaves no timer behind when it goes away', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'building', request: 'x', elapsed_seconds: 1 })
    const w = await mountCard()
    w.unmount()
    await vi.advanceTimersByTimeAsync(20000)
    expect(scripts.build).toHaveBeenCalledTimes(1)
  })

  it('adds the widget by its build, never its code, and puts it on Home', async () => {
    scripts.build.mockResolvedValue(ready)
    widgets.save.mockResolvedValue(panel)
    const w = await mountCard()
    await w.get('[data-test="widget-draft-title"]').setValue(' Sums ')
    await w.get('[data-test="widget-draft-add"]').trigger('click')
    await flushPromises()
    expect(widgets.save).toHaveBeenCalledWith({ build: 'b1', title: 'Sums' })
    expect(place).toHaveBeenCalledWith(panel)
    expect(w.emitted('added')).toHaveLength(1)
    expect(w.find('[data-test="widget-draft-open"]').exists()).toBe(true)
  })

  it('replaces a saved widget in its place, without a second card, and has open boards and lists read it again', async () => {
    const before = useAgentsRefresh().tick.value
    scripts.build.mockResolvedValue(ready)
    widgets.save.mockResolvedValue(panel)
    const w = await mountCard(card({ replaces: 'calculator', replaces_title: 'My calculator' }))
    expect(w.get('[data-test="widget-draft-add"]').text()).toBe('Replace “My calculator”')
    await w.get('[data-test="widget-draft-add"]').trigger('click')
    await flushPromises()
    expect(widgets.save).toHaveBeenCalledWith({ build: 'b1', title: 'Calculator', replaces: 'calculator' })
    expect(place).not.toHaveBeenCalled()
    expect(readPanels).toHaveBeenCalledTimes(1)
    expect(useAgentsRefresh().tick.value).toBe(before + 1)
  })

  it('says why a widget was not saved and keeps the button', async () => {
    scripts.build.mockResolvedValue(ready)
    widgets.save.mockRejectedValue(new Error('there are already 40 panels'))
    const w = await mountCard()
    await w.get('[data-test="widget-draft-add"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="widget-draft-error"]').text()).toContain('already 40 panels')
    expect(w.emitted('added')).toBeUndefined()
    expect(w.find('[data-test="widget-draft-add"]').exists()).toBe(true)
  })

  it('says a saved widget that could not be placed is still saved', async () => {
    scripts.build.mockResolvedValue(ready)
    widgets.save.mockResolvedValue(panel)
    place.mockRejectedValue(new Error('x'))
    const w = await mountCard()
    await w.get('[data-test="widget-draft-add"]').trigger('click')
    await flushPromises()
    expect(w.emitted('added')).toHaveLength(1)
    expect(w.emitted('settled')?.[0]?.[0]).toContain('The widget is saved')
    expect(w.get('[data-test="widget-draft-error"]').text()).toContain('The widget is saved')
  })

  it('shows a failure as text, a build that is gone, and an added card without asking the server', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'failed', sentence: 'It could not be built.', reason: '<b>no</b>', request: 'x', elapsed_seconds: 5 })
    const failed = await mountCard()
    expect(failed.text()).toContain('It could not be built.')
    expect(failed.text()).toContain('<b>no</b>')
    scripts.build.mockRejectedValue(missing())
    expect((await mountCard()).find('[data-test="widget-draft-gone"]').exists()).toBe(true)
    scripts.build.mockClear()
    expect((await mountCard(card({ added: true }))).find('[data-test="widget-draft-added"]').exists()).toBe(true)
    expect(scripts.build).not.toHaveBeenCalled()
  })

  const readings = [{ kind: 'number' as const, title: 'Total', tool: 'source__router', args: { read: 'summary' }, path: 'values[0].value' }]
  it('lists the exact calls of its readings, tries them only when asked, and saves them with the passphrase', async () => {
    scripts.build.mockResolvedValue(ready)
    widgets.saveWithReadings.mockResolvedValue(panel)
    panels.preview.mockResolvedValue({ pieces: [{ kind: 'number', title: 'Total', number: 7 }] })
    const w = await mountCard(card({ readings, every: 120 }))
    const calls = w.get('[data-test="widget-draft-readings"]').text()
    expect(calls).toContain('source__router')
    expect(calls).toContain('"read":"summary"')
    expect(panels.preview).not.toHaveBeenCalled()
    expect(w.get('[data-test="frame"]').attributes('data-readings')).not.toContain('"number":7')
    expect(w.get('[data-test="widget-draft-sample"]').text()).toContain('sample values')
    expect(w.getComponent({ name: 'WidgetFrame' }).props('sample')).toBe(true)
    await w.get('[data-test="widget-draft-read"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="frame"]').attributes('data-readings')).toContain('"number":7')
    expect(w.getComponent({ name: 'WidgetFrame' }).props('sample')).toBe(false)
    expect(w.find('[data-test="widget-draft-sample"]').exists()).toBe(false)
    await w.get('[data-test="widget-draft-add"]').trigger('click')
    await flushPromises()
    expect(widgets.saveWithReadings).toHaveBeenCalledWith({ build: 'b1', title: 'Calculator', readings, every: 120 })
    expect(widgets.save).not.toHaveBeenCalled()
  })

  it('takes the readings away from a widget with the passphrase too', async () => {
    scripts.build.mockResolvedValue(ready)
    widgets.saveWithReadings.mockResolvedValue(panel)
    const w = await mountCard(card({ replaces: 'gauge', replaces_title: 'Gauge', replaces_reads: true }))
    await w.get('[data-test="widget-draft-add"]').trigger('click')
    await flushPromises()
    expect(widgets.saveWithReadings).toHaveBeenCalledWith({ build: 'b1', title: 'Calculator', replaces: 'gauge', readings: [] })
  })

  it('has the draft changed in the owner\'s words, naming the build and its readings and never the code', async () => {
    scripts.build.mockResolvedValue(ready)
    widgets.change.mockResolvedValue({ build: 'b2' })
    const w = await mountCard(card({ readings }))
    await w.get('[data-test="widget-draft-change-toggle"]').trigger('click')
    await w.get('[data-test="widget-draft-change-words"]').setValue(' make it red ')
    await w.get('[data-test="widget-draft-change"] form').trigger('submit')
    await flushPromises()
    expect(widgets.change).toHaveBeenCalledWith({ build: 'b1', change: 'make it red', readings })
    expect(w.emitted('changed')).toEqual([['b2', 'make it red']])
  })

  it('offers a fix only once the widget reported a problem, and says why one was not started', async () => {
    scripts.build.mockResolvedValue(ready)
    widgets.change.mockRejectedValue(new Error('another build is running'))
    const w = await mountCard()
    expect(w.find('[data-test="widget-draft-fix"]').exists()).toBe(false)
    w.getComponent({ name: 'WidgetFrame' }).vm.$emit('fault', { name: 'TypeError', line: 3 })
    await flushPromises()
    await w.get('[data-test="widget-draft-fix"]').trigger('click')
    await flushPromises()
    expect(widgets.change).toHaveBeenCalledWith({ build: 'b1', error: { name: 'TypeError', line: 3 } })
    expect(w.get('[data-test="widget-draft-change-error"]').text()).toContain('another build is running')
    expect(w.emitted('changed')).toBeUndefined()
  })

  it('says what is wrong with how it looks and has that fixed, but an error first', async () => {
    scripts.build.mockResolvedValue(ready)
    widgets.change.mockResolvedValue({ build: 'b2' })
    const w = await mountCard()
    const frame = w.getComponent({ name: 'WidgetFrame' })
    expect(frame.attributes()).toHaveProperty('look')
    frame.vm.$emit('looks', ['cut', 'tiny'])
    await flushPromises()
    expect(w.get('[data-test="widget-draft-looks"]').text()).toBe('Some text is cut off at the side and too small to read.')
    frame.vm.$emit('fault', { name: 'TypeError', line: 3 })
    await flushPromises()
    expect(w.find('[data-test="widget-draft-fix-look"]').exists()).toBe(false)
    frame.vm.$emit('fault', null)
    await flushPromises()
    await w.get('[data-test="widget-draft-fix-look"]').trigger('click')
    await flushPromises()
    expect(widgets.change).toHaveBeenLastCalledWith({ build: 'b1', look: ['cut', 'tiny'] })
    expect(w.emitted('changed')).toEqual([['b2', 'fix how it looks']])
  })

  it('says why a build failed and how far it got, and tries it again as the build the server started', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'failed', failure: 'unfinished', sentence: 'The model never finished.', detail: 'It had written about 25202 characters.', request: 'x', elapsed_seconds: 5 })
    const w = await mountCard()
    expect(w.get('[data-test="widget-draft-failed-detail"]').text()).toContain('25202')
    widgets.retry.mockRejectedValueOnce(new HttpError('another build is running', '', 409)).mockResolvedValueOnce({ build: 'b2' })
    await w.get('[data-test="widget-draft-retry"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test="widget-draft-error"]').exists()).toBe(true)
    expect(w.emitted('retried')).toBeUndefined()
    await w.get('[data-test="widget-draft-retry"]').trigger('click')
    await flushPromises()
    expect(widgets.retry).toHaveBeenCalledWith('b1')
    expect(w.emitted('retried')).toEqual([['b2']])
  })

  it('offers no second try of a build the owner stopped', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'failed', failure: 'cancelled', sentence: 'The build was cancelled.', request: 'x', elapsed_seconds: 5 })
    expect((await mountCard()).find('[data-test="widget-draft-retry"]').exists()).toBe(false)
  })

  it('offers the way back from a change, also from one that failed', async () => {
    scripts.build.mockResolvedValue({ id: 'b2', state: 'failed', sentence: 'It could not be built.', request: 'x', elapsed_seconds: 5 })
    const w = await mountCard(card({ build: 'b2', before: 'b1', change: 'make it red' }))
    expect(w.get('[data-test="widget-draft-changed"]').text()).toContain('make it red')
    await w.get('[data-test="widget-draft-back"]').trigger('click')
    expect(w.emitted('back')).toHaveLength(1)
  })
})
