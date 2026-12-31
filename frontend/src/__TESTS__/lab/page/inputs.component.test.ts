import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { inputsOf } from '../../../lab/page/inputs'

function setUp(time = 0) {
  const said: any[] = []
  const pictures: (() => void)[] = []
  const clock = { time, seeking: false, playing: false, look: vi.fn(), nextFrame: (run: () => void) => { pictures.push(run) } }
  const inputs = inputsOf({ say: (m) => said.push(m), clock: clock as never })
  const settle = () => { for (const run of pictures.splice(0)) run() }
  return { inputs, said, clock, settle }
}
let warn: ReturnType<typeof vi.spyOn>
beforeEach(() => { warn = vi.spyOn(console, 'warn').mockImplementation(() => {}) })
afterEach(() => warn.mockRestore())

describe('the inputs of an experiment', () => {
  it('tells the page of all of them at once, and hands the script their values', () => {
    const { inputs, said, settle } = setUp()
    const wind = inputs.slider('Wind', { min: 0, max: 40, step: 1, value: 12, unit: 'm/s' })
    const kind = inputs.choice('Kind', { options: ['low', 'high'] })
    const rain = inputs.switch('Rain')
    inputs.button('Go', () => {})
    expect([wind.value, kind.value, rain.value]).toEqual([12, 'low', false])
    settle()
    expect(said).toHaveLength(1)
    expect(said[0].inputs.map((i: any) => [i.id, i.kind, i.label, i.value])).toEqual([['0', 'slider', 'Wind', 12], ['1', 'choice', 'Kind', 'low'], ['2', 'switch', 'Rain', false], ['3', 'button', 'Go', undefined]])
  })
  it('runs what the script gave when one is moved, and shows it while the picture stands still', () => {
    const { inputs, clock } = setUp()
    const [run, go] = [vi.fn(), vi.fn()]
    const wind = inputs.slider('Wind', { min: 0, max: 40, value: 12 }, run)
    inputs.button('Go', go)
    expect(run).not.toHaveBeenCalled()
    inputs.hear({ type: 'lab-input', id: '0', value: 30 })
    expect(run).toHaveBeenCalledExactlyOnceWith(30)
    expect(wind.value).toBe(30)
    expect(clock.look).toHaveBeenCalledWith(true)
    expect(clock.playing).toBe(false)
    // A press before it was ever played is a wish to see it go, as one on a button of the page's own is.
    inputs.hear({ type: 'lab-input', id: '1' })
    expect(go).toHaveBeenCalledOnce()
    expect(clock.playing).toBe(true)
  })
  it('takes no value that the input cannot have', () => {
    const { inputs } = setUp()
    const run = vi.fn()
    const wind = inputs.slider('Wind', { min: 0, max: 40, value: 12 }, run)
    const kind = inputs.choice('Kind', { options: ['low', 'high'], value: 'high' }, run)
    for (const [id, value] of [['0', '30'], ['0', NaN], ['1', 'other'], ['7', 1]] as const) inputs.hear({ type: 'lab-input', id, value })
    expect(run).not.toHaveBeenCalled()
    inputs.hear({ type: 'lab-input', id: '0', value: 99 })
    expect([wind.value, kind.value]).toEqual([40, 'high'])
  })
  it('follows a value the script sets, without running what listens', () => {
    const { inputs, said, settle } = setUp()
    const run = vi.fn()
    const wind = inputs.slider('Wind', { min: 0, max: 40, value: 12 }, run)
    settle()
    wind.value = 20
    wind.value = 21
    settle()
    expect(run).not.toHaveBeenCalled()
    expect(said).toHaveLength(2)
    expect(said[1].inputs[0]).toMatchObject({ value: 21, start: 12 })
  })
  it('puts all of them back to the start, and runs only those that moved', () => {
    const { inputs } = setUp()
    const [a, b] = [vi.fn(), vi.fn()]
    const wind = inputs.slider('Wind', { min: 0, max: 40, value: 12 }, a)
    inputs.switch('Rain', { value: true }, b)
    inputs.hear({ type: 'lab-input', id: '0', value: 30 })
    inputs.hear({ type: 'lab-inputs-reset' })
    expect(wind.value).toBe(12)
    expect(a).toHaveBeenLastCalledWith(12)
    expect(b).not.toHaveBeenCalled()
  })
  it('makes do with what a model leaves out or writes otherwise', () => {
    const { inputs, said, settle } = setUp()
    const run = vi.fn()
    inputs.slider('Size', run as never)
    inputs.choice('Kind', ['a', 'b'] as never, run)
    inputs.slider('Odd', { min: 5, max: 5, value: NaN })
    settle()
    expect(said[0].inputs[0]).toMatchObject({ min: 0, max: 1, value: 0.5 })
    expect(said[0].inputs[1]).toMatchObject({ options: ['a', 'b'], value: 'a' })
    expect(said[0].inputs[2].max).toBeGreaterThan(said[0].inputs[2].min)
    inputs.hear({ type: 'lab-input', id: '0', value: 0.7 })
    expect(run).toHaveBeenCalledWith(0.7)
  })
})

describe('an input that may move the view', () => {
  afterEach(() => { delete (globalThis as { labHold?: unknown }).labHold })
  it('is a choice or a button, which the owner takes to see something, and no slider or switch', () => {
    const asked: unknown[] = []
    ;(globalThis as { labHold?: unknown }).labHold = (run: () => void, by?: boolean) => { asked.push(by); run() }
    const { inputs } = setUp()
    inputs.choice('View', ['a', 'b'] as never, () => {})
    inputs.button('From above', () => {})
    inputs.slider('Wind', { min: 0, max: 9 }, () => {})
    inputs.switch('Rain', {}, () => {})
    for (const [id, value] of [['0', 'b'], ['1', undefined], ['2', 5], ['3', true]]) inputs.hear({ type: 'lab-input', id, value })
    expect(asked).toEqual([true, true, false, false])
  })
})
