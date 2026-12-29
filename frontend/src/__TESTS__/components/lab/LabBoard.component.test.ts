import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { resetServerVersion, useServerVersion } from '../../../composables/system/useServerVersion'
import LabBoard from '../../../components/lab/LabBoard.vue'
import { LabService } from '../../../services/lab/labService'
import { HttpError } from '../../../services/httpClient'
import { LAB_EXAMPLES_EACH, LAB_EXAMPLE_LIST, LAB_POLL_MS, LAB_REQUEST_MAX } from '../../../constants/lab'
import type { LabClock, LabExperiment, LabModelTotal, LabVersion } from '../../../types/lab'

const confirm = vi.hoisted(() => vi.fn())
const fetchVersion = vi.hoisted(() => vi.fn())
vi.mock('../../../services/admin/adminService', () => ({ AdminApiService: { fetchVersion } }))
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
vi.mock('../../../services/lab/labService', () => ({
  LabService: { list: vi.fn(), open: vi.fn(), code: vi.fn(), written: vi.fn(), create: vi.fn(), change: vi.fn(), retry: vi.fn(), stop: vi.fn(), update: vi.fn(), remove: vi.fn(), removeAll: vi.fn(), savePicture: vi.fn(), fault: vi.fn(), picture: (id: string, n: number) => `/pictures/${id}/${n}` },
}))
const library = vi.hoisted(() => vi.fn())
vi.mock('../../../services/lab/frameLibrary', () => ({ loadFrameLibrary: library }))
vi.mock('../../../composables/assistant/useAssistantModel', async () => {
  const { ref } = await import('vue')
  return { storedModel: () => ref(''), useModelChoice: () => ({ model: ref('m1'), options: ref([{ value: 'm1', label: 'M1' }]), primary: ref('m1') }) }
})
const redraw = vi.hoisted(() => vi.fn())
vi.mock('../../../utils/canvas/redraw', () => ({ redraw }))
const download = vi.hoisted(() => vi.fn())
vi.mock('../../../utils/download', () => ({ downloadBlob: download }))
/** What the page asks the frame for beside its time. */
const tell = vi.fn()
const restart = vi.fn()
const order = vi.fn()
const fill = vi.fn()
const Frame = defineComponent({
  props: { code: String, title: String, library: String }, emits: ['fault', 'clock', 'lab'],
  setup: (p, { expose, slots }) => { expose({ restart, order, tell }); return () => h('div', [h('div', { 'data-test': 'frame' }, p.code), slots.player?.({ canFill: true, fill })]) },
})
/** What the frame says of its time. */
const hear = async (more: Partial<LabClock> = {}) => {
  w.getComponent(Frame).vm.$emit('clock', { time: 0, playing: false, seeking: false, moves: true, restarts: false, fresh: false, ...more })
  await flushPromises()
}

const service = vi.mocked(LabService)
const at = '2026-12-25T10:00:00Z'
const version = (n: number, state: LabVersion['state'], more: Partial<LabVersion> = {}): LabVersion => ({ n, state, at, request: `request ${n}`, ...more })
const experiment = (versions: LabVersion[], more: Partial<LabExperiment> = {}): LabExperiment => ({ id: 'e1', title: 'A globe', created_at: at, updated_at: at, versions, ...more })

let kept: LabExperiment[]
let totals: LabModelTotal[]
let w: VueWrapper
const show = async (...experiments: LabExperiment[]) => {
  kept = experiments
  w = mount(LabBoard, { global: { stubs: { WidgetFrame: Frame } }, attachTo: document.body })
  await flushPromises()
}
const openFirst = async () => {
  await w.findAll('.session-row button')[0]!.trigger('click')
  await flushPromises()
}
const has = (name: string) => w.find(`[data-test="${name}"]`)

describe('the Lab', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.resetAllMocks()
    localStorage.clear()
    resetServerVersion()
    fetchVersion.mockResolvedValue({ version: 'v1' })
    service.fault.mockResolvedValue({})
    library.mockResolvedValue('the library')
    totals = []
    service.list.mockImplementation(async () => ({ models: totals, experiments: kept.map((e) => ({ id: e.id, title: e.title, pinned: !!e.pinned, purpose: e.purpose, state: e.versions[e.versions.length - 1]!.state, updated_at: e.updated_at, picture: e.versions.find((v) => v.picture)?.n })) }))
    service.open.mockImplementation(async (id) => {
      const e = kept.find((k) => k.id === id)
      if (!e) throw new HttpError('gone', '', 404)
      return structuredClone(e)
    })
    service.written.mockResolvedValue({ reply: 0, from: 0, next: 0, text: '' })
    service.code.mockImplementation(async (_id, n) => `<p>page ${n}</p>`)
  })
  afterEach(() => { w.unmount(); vi.useRealTimers() })

  it('puts an example in the box to be changed, and builds nothing by itself', async () => {
    await show()
    await w.findAll('[data-test="lab-example"]')[0]!.trigger('click')
    expect((has('lab-request').element as HTMLTextAreaElement).value).toBe(LAB_EXAMPLE_LIST[0]!.request)
    expect(service.create).not.toHaveBeenCalled()
    for (const e of LAB_EXAMPLE_LIST) expect(e.request.length).toBeLessThanOrEqual(LAB_REQUEST_MAX)
  })

  it('says which models wrote the experiments and what each took, and never shows a build without a count as nothing', async () => {
    totals = [
      { model: 'hy4-flash', builds: 3, failed: 1, prompt_tokens: 33_800, completion_tokens: 143_600, estimated: true, uncounted: 1 },
      { model: '', builds: 2, failed: 0, prompt_tokens: 0, completion_tokens: 0, estimated: false, uncounted: 2 },
    ]
    await show(experiment([version(1, 'ready')]))
    const rows = has('lab-models').findAll('tbody tr').map((r) => r.findAll('td, th').map((c) => c.text()))
    expect(rows[0]!.join('|')).toMatch(/hy4-flash.*3 \(1 failed\).*~33\.8K.*~143\.6K/)
    expect(rows[1]!.join('|')).toMatch(/Not noted.*2.*—.*—/)
    expect(has('lab-models').text()).toContain('3 builds have no count')
    await openFirst()
    expect(has('lab-models').exists()).toBe(false)
  })

  it('says beside each request what it took', async () => {
    await show(experiment([version(1, 'ready'), version(2, 'ready', { use: { model: 'hy4-flash', prompt_tokens: 11_000, completion_tokens: 30_000 } })]))
    await openFirst()
    expect(w.findAll('[data-test="lab-took"]').map((t) => t.text())).toEqual(['hy4-flash · 41K tokens'])
  })

  it('shows a few examples of every category, or all of the chosen one, and builds for that one', async () => {
    await show()
    const cards = () => w.findAll('[data-test="lab-example"]').map((c) => c.text())
    for (const name of ['Scene', 'Explain', 'Code']) {
      expect(cards().filter((t) => t.includes(name)), name).toHaveLength(LAB_EXAMPLES_EACH)
      expect(LAB_EXAMPLE_LIST.filter((e) => e.purpose === name.toLowerCase()).length, name).toBeGreaterThanOrEqual(6)
    }
    await has('lab-purpose').findAll('[role="radio"]')[2]!.trigger('click')
    expect(has('lab-purpose-help').text()).toContain('understand')
    expect(cards().length).toBe(LAB_EXAMPLE_LIST.filter((e) => e.purpose === 'explain').length)
    await has('lab-request').setValue('waves')
    service.create.mockImplementation(async () => { kept = [experiment([version(1, 'building')], { purpose: 'explain' })]; return kept[0]! })
    has('lab-request').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(service.create).toHaveBeenCalledWith('waves', 'm1', 'explain')
  })

  it('takes the category of an example with its words', async () => {
    await show()
    await w.findAll('[data-test="lab-example"]').find((c) => c.text().includes('Prime'))!.trigger('click')
    expect(has('lab-purpose').get('[aria-checked="true"]').text()).toBe('Code')
  })

  it('filters the list by category once one has any, and sets the category of an open one', async () => {
    await show(experiment([version(1, 'ready')]), experiment([version(1, 'ready')], { id: 'e2', title: 'Old one' }))
    expect(has('lab-filter').exists()).toBe(false)
    await openFirst()
    service.update.mockImplementation(async (_id, edit) => { kept = [{ ...kept[0]!, ...edit }, kept[1]!]; return kept[0]! })
    await has('lab-purpose-set').setValue('explain')
    await flushPromises()
    expect(service.update).toHaveBeenCalledWith('e1', { purpose: 'explain' })
    const pick = (i: number) => has('lab-filter').findAll('[role="radio"]')[i]!.trigger('click')
    expect(w.findAll('.session-row')).toHaveLength(2)
    await pick(2)
    expect(w.findAll('.session-row').map((r) => r.text())).toEqual([expect.stringContaining('A globe')])
    await pick(3)
    expect(w.findAll('.session-row')).toHaveLength(0)
    expect(w.text()).toContain('None in this category.')
  })

  it('creates one, follows its build and runs it when it is done', async () => {
    await show()
    await has('lab-request').setValue(' a globe ')
    service.create.mockImplementation(async () => { kept = [experiment([version(1, 'building')])]; return kept[0]! })
    await has('lab-request').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(service.create).toHaveBeenCalledWith('a globe', 'm1', '')
    expect(has('lab-building').exists()).toBe(true)
    kept = [experiment([version(1, 'ready')])]
    await vi.advanceTimersByTimeAsync(LAB_POLL_MS)
    await flushPromises()
    expect(has('lab-building').exists()).toBe(false)
    expect(has('frame').text()).toBe('<p>page 1</p>')
    const reads = service.list.mock.calls.length
    await vi.advanceTimersByTimeAsync(LAB_POLL_MS * 3)
    expect(service.list.mock.calls.length).toBe(reads)
  })

  it('keeps the words, and says why, when the build was refused', async () => {
    await show()
    await has('lab-request').setValue('a globe')
    service.create.mockRejectedValue(new HttpError('another build is running', '', 409))
    await has('lab-request').element.closest('form')!.dispatchEvent(new Event('submit'))
    await vi.advanceTimersByTimeAsync(LAB_POLL_MS * 2)
    await flushPromises()
    expect(has('lab-start-problem').text()).toContain('another build is running')
    expect((has('lab-request').element as HTMLTextAreaElement).value).toBe('a globe')
  })

  it('leaves the last finished version on the screen while a change is built or has failed', async () => {
    await show(experiment([version(1, 'ready'), version(2, 'failed', { sentence: 'It did not work.' })]))
    await openFirst()
    expect(has('lab-failed').text()).toContain('It did not work.')
    expect(has('frame').text()).toBe('<p>page 1</p>')
    service.retry.mockImplementation(async () => { kept = [experiment([version(1, 'ready'), version(2, 'failed'), version(3, 'building')])]; return kept[0]! })
    await has('lab-retry').trigger('click')
    await flushPromises()
    expect(has('lab-building').exists()).toBe(true)
    expect(has('frame').text()).toBe('<p>page 1</p>')
  })

  it('shows how much a running build has written, how fast, and when it has gone quiet', async () => {
    const running = (tokens: number, more: object = {}) => experiment([version(1, 'building')], { build: { id: 'b1', state: 'building', request: 'r', stage: 'thinking', tokens, try: 1, elapsed_seconds: 650, ...more } })
    await show(running(263_000))
    await openFirst()
    expect(has('lab-written').text()).toBe('~263K tokens')
    for (let i = 1; i <= 5; i++) {
      kept = [running(263_000 + i * 800)]
      await vi.advanceTimersByTimeAsync(LAB_POLL_MS)
    }
    expect(has('lab-written').text()).toBe('~267K tokens · 400 tokens/s')
    expect(has('lab-building').get('[role="status"]').text()).not.toContain('267')
    expect(has('lab-quiet').exists()).toBe(false)
    kept = [running(1200, { stage: 'writing', try: 2, idle_seconds: 95 })]
    await vi.advanceTimersByTimeAsync(LAB_POLL_MS)
    expect(has('lab-written').text()).toContain('~1.2K tokens')
    expect(has('lab-building').text()).toContain('attempt 2')
    // How fast it went is drawn in the log, which is closed until it is asked for.
    expect(has('lab-speed').exists()).toBe(false)
    await has('lab-log-toggle').trigger('click')
    expect(has('lab-speed').findAll('[data-test="spark-bar"]')).toHaveLength(5)
    expect(w.findAll('[data-test="lab-step"]').map((s) => s.text())).toEqual(['10:50  Reasoning', expect.stringContaining('attempt 2')])
    expect(has('lab-quiet').text()).toContain('1m 35s')
  })

  it('says which model writes a running build, before it has written anything', async () => {
    await show(experiment([version(1, 'building')], { build: { id: 'b1', state: 'building', request: 'r', model: 'glm-big', stage: 'asking', try: 1, elapsed_seconds: 2 } }))
    await openFirst()
    expect(has('lab-written').text()).toBe('glm-big')
  })

  it('shows nothing of the log until it is opened, then the code as text, and nothing again when it is closed', async () => {
    service.written.mockResolvedValue({ reply: 1, from: 0, next: 9, text: '<b>hi</b>' })
    await show(experiment([version(1, 'building')], { build: { id: 'b1', state: 'building', request: 'r', stage: 'writing', chars: 9, try: 1, elapsed_seconds: 65 } }))
    await openFirst()
    expect(service.written).toHaveBeenCalledWith('e1', 0, 0)
    const button = has('lab-log-toggle')
    expect(button.attributes('aria-expanded')).toBe('false')
    expect(has('lab-terminal').exists()).toBe(false)
    await button.trigger('click')
    expect(button.attributes('aria-expanded')).toBe('true')
    expect(has('lab-terminal-code').text()).toBe('<b>hi</b>')
    await button.trigger('click')
    expect(has('lab-terminal').exists()).toBe(false)
  })

  it('changes the version that is shown, not always the last', async () => {
    await show(experiment([version(1, 'ready'), version(2, 'ready')]))
    await openFirst()
    expect(has('frame').text()).toBe('<p>page 2</p>')
    await has('lab-show').trigger('click')
    await flushPromises()
    expect(has('frame').text()).toBe('<p>page 1</p>')
    service.change.mockImplementation(async () => { kept = [experiment([version(1, 'ready'), version(2, 'ready'), version(3, 'building')])]; return kept[0]! })
    await has('lab-change-words').setValue('make it red')
    await has('lab-change-words').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(service.change).toHaveBeenCalledWith('e1', 1, { request: 'make it red' })
    expect(has('lab-building').exists()).toBe(true)
  })

  it('does not start the picture again when a build begins beside it', async () => {
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    const picture = has('frame').element
    kept = [experiment([version(1, 'ready'), version(2, 'building')])]
    service.change.mockResolvedValue(kept[0]!)
    await has('lab-change-words').setValue('make it red')
    has('lab-change-words').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(has('lab-building').exists()).toBe(true)
    expect(has('frame').element).toBe(picture)
  })

  it('tells the model of an error only when the owner asks, and then only its kind and line', async () => {
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    expect(has('lab-fix').exists()).toBe(false)
    w.getComponent(Frame).vm.$emit('fault', { name: 'TypeError', line: 3 })
    await flushPromises()
    expect(service.change).not.toHaveBeenCalled()
    service.change.mockResolvedValue(experiment([version(1, 'ready'), version(2, 'building')]))
    await has('lab-fix').trigger('click')
    expect(service.change).toHaveBeenCalledWith('e1', 1, { error: { name: 'TypeError', line: 3 } })
  })

  it('has an error noted on the server as it happens, and works on when that fails', async () => {
    service.fault.mockRejectedValue(new Error('down'))
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    w.getComponent(Frame).vm.$emit('fault', null)
    w.getComponent(Frame).vm.$emit('fault', { name: 'TypeError', line: 3 })
    await flushPromises()
    expect(service.fault.mock.calls).toEqual([['e1', 1, { name: 'TypeError', line: 3 }]])
    expect(has('lab-fix').exists()).toBe(true)
  })

  it('offers a reload in place of a fix in a tab that is older than the server', async () => {
    await useServerVersion().check()
    fetchVersion.mockResolvedValue({ version: 'v2' })
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    expect(has('lab-stale').exists()).toBe(true)
    w.getComponent(Frame).vm.$emit('fault', { name: 'ReferenceError', line: 456 })
    await flushPromises()
    expect(has('lab-fix').exists()).toBe(false)
    expect(has('lab-reload').exists()).toBe(true)
  })

  it('opens on the first picture, standing still, and plays, waits and hurries when asked', async () => {
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    expect(library).toHaveBeenCalledWith('<p>page 1</p>')
    expect(has('frame').exists()).toBe(true)
    expect(has('lab-player').exists()).toBe(false)
    await hear({ fresh: true })
    expect(order).toHaveBeenCalledExactlyOnceWith({ speed: 1 })
    expect(has('lab-play').attributes('aria-label')).toBe('Play')
    expect(has('lab-restart').exists()).toBe(false)
    await has('lab-play').trigger('click')
    expect(order).toHaveBeenLastCalledWith({ playing: true })
    expect(has('lab-play').attributes('aria-label')).toBe('Pause')
    await hear({ time: 42, playing: true })
    expect(has('lab-time').text()).toBe('0:42')
    expect(has('lab-timeline').attributes('max')).toBe('60')
    await has('lab-speed-choice').setValue('4')
    expect(order).toHaveBeenLastCalledWith({ speed: 4 })
    await has('widget-full').trigger('click')
    expect(fill).toHaveBeenCalledOnce()
  })

  it('goes to a later place at once and to an earlier one by starting again, playing as before', async () => {
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    await hear({ fresh: true })
    await hear({ time: 10, playing: true })
    const line = has('lab-timeline')
    const drag = async (to: number) => { (line.element as HTMLInputElement).value = String(to); await line.trigger('input') }
    order.mockClear()
    await drag(20)
    expect(has('lab-time').text()).toBe('0:20')
    expect(order).not.toHaveBeenCalled()
    await line.trigger('change')
    expect(order).toHaveBeenLastCalledWith({ playing: true, seek: 20 })
    await hear({ time: 20, playing: true })
    await drag(5)
    await line.trigger('change')
    expect(restart).toHaveBeenCalledOnce()
    expect(has('lab-player').exists()).toBe(true)
    await hear({ fresh: true })
    expect(order).toHaveBeenLastCalledWith({ speed: 1, playing: true, seek: 5 })
    // Its own Start again is pressed when it has one: what was set on its page stays.
    await hear({ time: 8, restarts: true })
    await has('lab-again').trigger('click')
    expect(order).toHaveBeenLastCalledWith({ again: true, playing: false })
    expect(restart).toHaveBeenCalledOnce()
  })

  it('has no player for one that does not move, only a way to start it again', async () => {
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    await hear({ fresh: true, moves: false })
    expect(order).not.toHaveBeenCalled()
    expect(has('lab-player').exists()).toBe(false)
    await has('lab-restart').trigger('click')
    expect(restart).toHaveBeenCalledOnce()
  })

  it('deletes only after a question, and closes what is gone', async () => {
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    confirm.mockResolvedValue(false)
    await has('sessions-clear').trigger('click')
    await flushPromises()
    expect(service.removeAll).not.toHaveBeenCalled()
    confirm.mockResolvedValue(true)
    service.removeAll.mockImplementation(async () => { kept = [] })
    await has('sessions-clear').trigger('click')
    await flushPromises()
    expect(service.removeAll).toHaveBeenCalled()
    expect(has('lab-start').exists()).toBe(true)
    expect(has('lab-experiment').exists()).toBe(false)
  })

  it('lists the pinned ones first, with the pins the server keeps', async () => {
    await show(experiment([version(1, 'ready')]), experiment([version(1, 'building')], { id: 'e2', title: 'Pinned one', pinned: true }))
    expect(w.findAll('[data-test="session-group"]')[0]!.text()).toBe('Pinned')
    expect(w.findAll('.session-row')[0]!.text()).toContain('Pinned one')
    expect(w.findAll('.session-row')[0]!.text()).toContain('Building')
  })

  /** The frame answers the last question for its picture. */
  const answers = async (url: string) => {
    const asked = tell.mock.calls.map(([m]) => m).filter((m) => m.type === 'lab-picture').slice(-1)[0]!
    w.getComponent(Frame).vm.$emit('lab', { type: 'picture', ask: asked.ask, url })
    await flushPromises()
    return asked
  }
  const small = new Blob(['jpg'], { type: 'image/jpeg' })

  it('keeps a small picture of a version the first time it is shown, and none of one that has it', async () => {
    redraw.mockResolvedValue(small)
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    await hear({ fresh: true })
    await vi.advanceTimersByTimeAsync(2000)
    expect((await answers('data:image/png;base64,AAAA')).width).toBe(320)
    expect(redraw).toHaveBeenCalledWith('data:image/png;base64,AAAA', 320, 'image/jpeg', 0.8)
    expect(service.savePicture).toHaveBeenCalledExactlyOnceWith('e1', 1, small)
    w.unmount()
    tell.mockReset()
    await show(experiment([version(1, 'ready', { picture: true })]))
    expect(has('session-picture').attributes('src')).toBe('/pictures/e1/1')
    await openFirst()
    await hear({ fresh: true })
    await vi.advanceTimersByTimeAsync(2000)
    expect(tell).not.toHaveBeenCalled()
    expect(has('lab-version-picture').attributes('src')).toBe('/pictures/e1/1')
  })

  it('saves the picture as a file, and says so when there is none', async () => {
    const file = new Blob(['png'])
    redraw.mockResolvedValue(file)
    await show(experiment([version(1, 'ready', { picture: true })]))
    await openFirst()
    await has('lab-save-picture').trigger('click')
    await answers('data:image/png;base64,AAAA')
    expect(download).toHaveBeenCalledExactlyOnceWith('a-globe-v1.png', file)
    await has('lab-save-picture').trigger('click')
    await answers('')
    expect(has('lab-no-picture').exists()).toBe(true)
    expect(download).toHaveBeenCalledTimes(1)
  })

  it('sends the picture to the model only with the change the owner asked it for', async () => {
    redraw.mockResolvedValue(small)
    await show(experiment([version(1, 'ready', { picture: true })]))
    service.change.mockImplementation(async () => {
      kept = [experiment([version(1, 'ready', { picture: true }), version(2, 'ready', { from: 1, seen: true })])]
      return kept[0]!
    })
    await openFirst()
    await has('lab-change-words').setValue('larger')
    await has('lab-send-picture').get('input').setValue(true)
    await w.get('form').trigger('submit')
    expect(service.change).not.toHaveBeenCalled()
    expect((await answers('data:image/png;base64,AAAA')).width).toBe(1024)
    await flushPromises()
    expect(service.change).toHaveBeenCalledExactlyOnceWith('e1', 1, { request: 'larger', picture: btoa('jpg') })
    expect(w.text()).toContain('with its picture')
    await has('lab-change-words').setValue('smaller')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(service.change).toHaveBeenLastCalledWith('e1', 2, { request: 'smaller' })
  })

  it('sends nothing when the picture that was to go along cannot be taken', async () => {
    await show(experiment([version(1, 'ready', { picture: true })]))
    await openFirst()
    await has('lab-change-words').setValue('larger')
    await has('lab-send-picture').get('input').setValue(true)
    await w.get('form').trigger('submit')
    await vi.advanceTimersByTimeAsync(7000)
    expect(service.change).not.toHaveBeenCalled()
    expect(has('lab-no-picture').exists()).toBe(true)
    expect((has('lab-change-words').element as HTMLTextAreaElement).value).toBe('larger')
  })

  it('shows two versions beside each other until told otherwise', async () => {
    await show(experiment([version(1, 'ready', { picture: true }), version(2, 'ready', { picture: true })]))
    await openFirst()
    const pages = () => w.findAll('[data-test="frame"]').map((f) => f.text())
    await has('lab-compare').trigger('click')
    await flushPromises()
    expect(pages()).toEqual(['<p>page 2</p>', '<p>page 1</p>'])
    expect(has('lab-compare').exists()).toBe(false)
    await has('lab-compare-end').trigger('click')
    expect(pages()).toEqual(['<p>page 2</p>'])
    await has('lab-compare').trigger('click')
    await has('lab-show').trigger('click')
    await flushPromises()
    expect(pages()).toEqual(['<p>page 1</p>'])
  })
})

describe('the Lab on a desktop', () => {
  const widthOf = (width: number) => (window as unknown as { happyDOM: { setViewport(size: { width: number }): void } }).happyDOM.setViewport({ width })
  const space = () => document.body.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true, cancelable: true }))
  beforeEach(() => {
    vi.resetAllMocks()
    localStorage.clear()
    widthOf(1440)
    fetchVersion.mockResolvedValue({ version: 'v1' })
    library.mockResolvedValue('the library')
    kept = [experiment([version(1, 'ready')])]
    service.list.mockResolvedValue({ models: [], experiments: [{ id: 'e1', title: 'A globe', pinned: false, state: 'ready', updated_at: at }] })
    service.open.mockImplementation(async () => structuredClone(kept[0]!))
    service.written.mockResolvedValue({ reply: 0, from: 0, next: 0, text: '' })
    service.code.mockResolvedValue('<p>page 1</p>')
  })
  afterEach(() => { w.unmount(); widthOf(1024) })

  it('puts the list away, and keeps it away the next time', async () => {
    await show(...kept)
    const fold = () => has('lab-list-fold')
    expect(fold().attributes('aria-expanded')).toBe('true')
    await fold().trigger('click')
    expect(fold().attributes('aria-expanded')).toBe('false')
    expect(w.get('.session-row').isVisible()).toBe(false)
    w.unmount()
    await show(...kept)
    expect(has('lab-list-fold').attributes('aria-label')).toBe('Show the list')
  })

  it('plays and pauses the open experiment with Space', async () => {
    await show(...kept)
    await openFirst()
    await hear({ fresh: true })
    order.mockClear()
    space()
    await flushPromises()
    expect(order).toHaveBeenCalledExactlyOnceWith({ playing: true })
    space()
    expect(order).toHaveBeenLastCalledWith({ playing: false })
  })
})

describe('the seed of an experiment', () => {
  const given = () => w.findComponent(Frame).props('library') as string

  it('goes to the frame, the same for every version of it', async () => {
    library.mockResolvedValue('the library')
    await show(experiment([version(1, 'ready')]))
    const first = given()
    expect(first).toMatch(/^globalThis\.labSeed = \d{1,3};\nthe library$/)
    w.unmount()
    await show(experiment([version(1, 'ready'), version(2, 'ready')]))
    expect(given()).toBe(first)
  })
})
