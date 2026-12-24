import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { ModelTune as Tune, ModelTuneView } from '../../../types/modelTune'

const api = vi.hoisted(() => ({ tune: vi.fn(), startTune: vi.fn(), stopTune: vi.fn() }))
vi.mock('../../../services/modelTuneService', () => ({ ModelTuneService: api }))
import ModelTune from '../../../components/models/ModelTune.vue'
import { TUNE_POLL_MS } from '../../../constants/modelTune'

const PRESET = ['--ubatch-size', '1024']
const tuneOf = (extra: Partial<Tune> = {}): Tune => ({ kind: 'quick', state: 'done', started_at: '', limit_minutes: 30, keep_free_mb: 0, spent_seconds: 125, base_args: ['-c', '4096'], ...extra })
const viewOf = (tune: Tune | null, extra: Partial<ModelTuneView> = {}): ModelTuneView => ({ tune, measurements: [], args: ['-c', '4096'], quick_limit_minutes: 10, default_limit_minutes: 30, min_limit_minutes: 5, max_limit_minutes: 240, default_keep_free_mb: 1024, ...extra })
const FOUND = tuneOf({ preset: { args: PRESET, changes: [{ setting: 'micro_batch', from: '', to: '1024' }], faster: 0.21 } })

async function open(view: ModelTuneView) {
  api.tune.mockResolvedValue(view)
  const w = mount(ModelTune, { props: { model: 'Qwen 3' }, global: { stubs: { Icon: true } } })
  await flushPromises()
  await w.find('button').trigger('click')
  return w
}

describe('ModelTune', () => {
  beforeEach(() => vi.clearAllMocks())
  afterEach(() => vi.useRealTimers())

  it('starts a quick tune with one press, and says the most it takes', async () => {
    const w = await open(viewOf(null))
    expect(w.find('[data-test="tune-limit"]').exists()).toBe(false)
    expect(w.text()).toContain('At most 10 minutes')
    await w.find('[data-test="tune-start"]').trigger('click')
    expect(api.startTune).toHaveBeenCalledWith('Qwen 3', { kind: 'quick', keep_free_mb: 1024 })
  })
  it('gives a full tune 30 minutes, or the time the owner picks', async () => {
    const w = await open(viewOf(null))
    await w.findAll('[data-test="tune-kind"] [role="radio"]')[1]!.trigger('click')
    const limit = w.find('[data-test="tune-limit"]')
    expect((limit.element as HTMLSelectElement).value).toBe('30')
    await w.find('[data-test="tune-start"]').trigger('click')
    expect(api.startTune).toHaveBeenLastCalledWith('Qwen 3', { kind: 'full', keep_free_mb: 1024, limit_minutes: 30 })
    await flushPromises()
    await limit.setValue('120')
    expect(w.text()).toContain('At most 2 hours')
    await w.find('[data-test="tune-start"]').trigger('click')
    expect(api.startTune).toHaveBeenLastCalledWith('Qwen 3', { kind: 'full', keep_free_mb: 1024, limit_minutes: 120 })
  })
  it('shows one entry for goals that agree, with the answers and the way to use it', async () => {
    const options = [
      { args: ['-c', '4096'], changes: null, seconds: 100, faster: 0, passed: 27, asked: 30, goals: ['quality' as const] },
      { args: PRESET, changes: [{ setting: 'micro_batch', from: '', to: '1024' }], seconds: 60, faster: 0.4, passed: 26, asked: 30, goals: ['balanced' as const, 'performance' as const] },
    ]
    const w = await open(viewOf(tuneOf({ kind: 'full', options, preset: FOUND.preset })))
    const entries = w.findAll('[data-test="tune-goals"] li')
    expect(entries.map((e) => e.text())).toEqual([
      expect.stringMatching(/Quality.*27 of 30 tasks right.*What the model has now/s),
      expect.stringMatching(/Balanced, Performance.*26 of 30 tasks right, about 40\.0% less time.*Micro batch size/s),
    ])
    expect(w.find('[data-test="tune-preset"]').exists()).toBe(false)
    await w.find('[data-test="goal-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([[{ args: PRESET, defaults: false }]])
  })
  it('says why it waits, follows it, and can stop it', async () => {
    vi.useFakeTimers()
    const w = await open(viewOf(tuneOf({ state: 'waiting', reason: 'A model is in use.' })))
    expect(w.find('[data-test="tune-state"]').text()).toMatch(/Waiting.*2 of 30 minutes used.*A model is in use/s)
    expect(w.find('[data-test="tune-start"]').exists()).toBe(false)
    vi.advanceTimersByTime(TUNE_POLL_MS)
    expect(api.tune).toHaveBeenCalledTimes(2)
    await w.find('[data-test="tune-stop"]').trigger('click')
    expect(api.stopTune).toHaveBeenCalledWith('Qwen 3')
    w.unmount()
  })
  it('asks nothing more once a tune has ended', async () => {
    vi.useFakeTimers()
    const w = await open(viewOf(FOUND))
    vi.advanceTimersByTime(TUNE_POLL_MS * 3)
    expect(api.tune).toHaveBeenCalledTimes(1)
    w.unmount()
  })
  it('suggests, marked as speed only, and hands the arguments to the editor without saving', async () => {
    const w = await open(viewOf(FOUND))
    expect(w.find('[data-test="tune-preset"]').text()).toMatch(/Faster settings found.*21\.0% less time.*Micro batch size.*Speed only, quality not tested/s)
    await w.find('[data-test="tune-use"]').trigger('click')
    expect(w.emitted('use')).toEqual([[{ args: PRESET, defaults: false }]])
  })
  it('saves from here once the settings are taken', async () => {
    const w = await open(viewOf(FOUND))
    expect(w.find('[data-test="tune-save"]').exists()).toBe(false)
    await w.find('[data-test="tune-use"]').trigger('click')
    await w.find('[data-test="tune-save"]').trigger('click')
    expect(w.emitted('save')).toHaveLength(1)
  })
  it('keeps as much of the card free as the owner asks, starting from the last choice', async () => {
    const w = await open(viewOf(tuneOf({ keep_free_mb: 2048 })))
    const keep = w.find('[data-test="tune-keep-free"]')
    expect((keep.element as HTMLSelectElement).value).toBe('2048')
    await keep.setValue('0')
    await w.find('[data-test="tune-start"]').trigger('click')
    expect(api.startTune).toHaveBeenCalledWith('Qwen 3', { kind: 'quick', keep_free_mb: 0 })
  })
  it('says what slower settings are for, what the card has left, and that the computer was busy', async () => {
    const at = (args: string[], card_free_mb: number, busy_percent = 0) => ({ args, lengths: [500], at: '', outdated: false, card_free_mb, busy_percent, points: [{ prompt_tokens: 500, read_per_second: 1, write_per_second: 1, seconds: 1 }] })
    const w = await open(viewOf(tuneOf({ preset: { ...FOUND.preset!, faster: -0.12 } }), { measurements: [at(['-c', '4096'], 100, 55), at(PRESET, 1536)] }))
    expect(w.find('[data-test="tune-preset"]').text()).toMatch(/keep the graphics card free.*12\.0% more time.*100 MB now, 1\.5 GB with these/s)
    expect(w.find('[data-test="tune-speed"]').text()).toBe('Speed now: answers at 1.0 and reads at 1.0 tokens/s.')
    expect(w.find('[data-test="tune-preset"]').text()).toContain('Answers: 1.0 → 1.0 tokens/s. Reads: 1.0 → 1.0 tokens/s.')
    expect(w.find('[data-test="tune-busy"]').text()).toContain('55.0%')
    await w.find('[data-test="tune-again"]').trigger('click')
    expect(api.startTune).toHaveBeenCalledWith('Qwen 3', { kind: 'quick', keep_free_mb: 1024, again: true })
  })
  it('names what it measures now', async () => {
    const w = await open(viewOf(tuneOf({ state: 'running', step: 'speed', trying: ['-c', '4096', '--ubatch-size', '1024'] })))
    expect(w.find('[data-test="tune-step"]').text()).toBe('Measuring speed: --ubatch-size 1024')
    w.unmount()
  })
  it('offers the way back once the model runs with them, to the default arguments when it had those', async () => {
    const w = await open(viewOf({ ...FOUND, base_from_defaults: true }, { args: PRESET }))
    expect(w.find('[data-test="tune-use"]').exists()).toBe(false)
    await w.find('[data-test="tune-back"]').trigger('click')
    expect(w.emitted('use')).toEqual([[{ args: ['-c', '4096'], defaults: true }]])
  })
  it('shows a refusal of the server', async () => {
    api.startTune.mockRejectedValue(new Error('this model is being tuned already'))
    const w = await open(viewOf(null))
    await w.find('[data-test="tune-start"]').trigger('click')
    await flushPromises()
    expect(w.find('[role="alert"]').text()).toContain('being tuned already')
  })
  it('names a tune that found nothing better', async () => {
    expect((await open(viewOf(tuneOf()))).find('[data-test="tune-nothing"]').exists()).toBe(true)
  })
})
