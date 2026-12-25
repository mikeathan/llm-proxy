import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import LabBoard from '../../../components/lab/LabBoard.vue'
import { LabService } from '../../../services/lab/labService'
import { HttpError } from '../../../services/httpClient'
import { LAB_EXAMPLE_LIST, LAB_POLL_MS, LAB_REQUEST_MAX } from '../../../constants/lab'
import type { LabExperiment, LabVersion } from '../../../types/lab'

const confirm = vi.hoisted(() => vi.fn())
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
vi.mock('../../../services/lab/labService', () => ({
  LabService: { list: vi.fn(), open: vi.fn(), code: vi.fn(), create: vi.fn(), change: vi.fn(), retry: vi.fn(), stop: vi.fn(), update: vi.fn(), remove: vi.fn(), removeAll: vi.fn() },
}))
const library = vi.hoisted(() => vi.fn())
vi.mock('../../../services/lab/frameLibrary', () => ({ loadFrameLibrary: library }))
vi.mock('../../../composables/assistant/useAssistantModel', async () => {
  const { ref } = await import('vue')
  return { storedModel: () => ref(''), useModelChoice: () => ({ model: ref('m1'), options: ref([{ value: 'm1', label: 'M1' }]), primary: ref('m1') }) }
})
const Frame = defineComponent({
  props: { code: String, title: String, library: String }, emits: ['fault'],
  setup: (p, { expose }) => { expose({ restart() {} }); return () => h('div', { 'data-test': 'frame' }, p.code) },
})

const service = vi.mocked(LabService)
const at = '2026-12-25T10:00:00Z'
const version = (n: number, state: LabVersion['state'], more: Partial<LabVersion> = {}): LabVersion => ({ n, state, at, request: `request ${n}`, ...more })
const experiment = (versions: LabVersion[], more: Partial<LabExperiment> = {}): LabExperiment => ({ id: 'e1', title: 'A globe', created_at: at, updated_at: at, versions, ...more })

let kept: LabExperiment[]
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
const play = async () => {
  await has('lab-play').trigger('click')
  await flushPromises()
}
const has = (name: string) => w.find(`[data-test="${name}"]`)

describe('the Lab', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.resetAllMocks()
    localStorage.clear()
    library.mockResolvedValue('the library')
    service.list.mockImplementation(async () => kept.map((e) => ({ id: e.id, title: e.title, pinned: !!e.pinned, state: e.versions[e.versions.length - 1]!.state, updated_at: e.updated_at })))
    service.open.mockImplementation(async (id) => {
      const e = kept.find((k) => k.id === id)
      if (!e) throw new HttpError('gone', '', 404)
      return structuredClone(e)
    })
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

  it('creates one, follows its build and runs it when it is done', async () => {
    await show()
    await has('lab-request').setValue(' a globe ')
    service.create.mockImplementation(async () => { kept = [experiment([version(1, 'building')])]; return kept[0]! })
    await has('lab-request').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(service.create).toHaveBeenCalledWith('a globe', 'm1')
    expect(has('lab-building').exists()).toBe(true)
    kept = [experiment([version(1, 'ready')])]
    await vi.advanceTimersByTimeAsync(LAB_POLL_MS)
    await flushPromises()
    expect(has('lab-building').exists()).toBe(false)
    await play()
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
    await play()
    expect(has('frame').text()).toBe('<p>page 1</p>')
    service.retry.mockImplementation(async () => { kept = [experiment([version(1, 'ready'), version(2, 'failed'), version(3, 'building')])]; return kept[0]! })
    await has('lab-retry').trigger('click')
    await flushPromises()
    expect(has('lab-building').exists()).toBe(true)
    expect(has('frame').text()).toBe('<p>page 1</p>')
  })

  it('changes the version that is shown, not always the last', async () => {
    await show(experiment([version(1, 'ready'), version(2, 'ready')]))
    await openFirst()
    await play()
    expect(has('frame').text()).toBe('<p>page 2</p>')
    await has('lab-show').trigger('click')
    await flushPromises()
    expect(has('frame').exists()).toBe(false)
    await play()
    expect(has('frame').text()).toBe('<p>page 1</p>')
    service.change.mockResolvedValue(experiment([version(1, 'ready'), version(2, 'ready'), version(3, 'building')]))
    await has('lab-change-words').setValue('make it red')
    await has('lab-change-words').element.closest('form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    expect(service.change).toHaveBeenCalledWith('e1', 1, { request: 'make it red' })
  })

  it('tells the model of an error only when the owner asks, and then only its kind and line', async () => {
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    expect(has('lab-fix').exists()).toBe(false)
    await play()
    w.getComponent(Frame).vm.$emit('fault', { name: 'TypeError', line: 3 })
    await flushPromises()
    expect(service.change).not.toHaveBeenCalled()
    service.change.mockResolvedValue(experiment([version(1, 'ready'), version(2, 'building')]))
    await has('lab-fix').trigger('click')
    expect(service.change).toHaveBeenCalledWith('e1', 1, { error: { name: 'TypeError', line: 3 } })
  })

  it('runs nothing until Play is pressed, and Stop takes it away', async () => {
    await show(experiment([version(1, 'ready')]))
    await openFirst()
    expect(has('frame').exists()).toBe(false)
    expect(library).not.toHaveBeenCalled()
    await play()
    expect(library).toHaveBeenCalledWith('<p>page 1</p>')
    expect(has('frame').exists()).toBe(true)
    await has('lab-halt').trigger('click')
    expect(has('frame').exists()).toBe(false)
    expect(has('lab-play').exists()).toBe(true)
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
})
