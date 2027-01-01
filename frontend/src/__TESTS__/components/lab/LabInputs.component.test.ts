import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import LabInputs from '../../../components/lab/LabInputs.vue'
import type { LabInput } from '../../../types/lab/frame'

const ALL: LabInput[] = [
  { id: '0', kind: 'slider', label: 'Wind', min: 0, max: 40, step: 0.5, value: 12, start: 12, unit: 'm/s' },
  { id: '1', kind: 'choice', label: 'Weather', options: ['<b>calm</b>', 'storm'], value: 'storm', start: 'storm' },
  { id: '2', kind: 'switch', label: 'Lamp', value: true, start: true },
  { id: '3', kind: 'button', label: 'Strike' },
]

/** The viewport, so that media queries answer as `innerWidth` does. */
const widthOf = (width: number) => (window as unknown as { happyDOM: { setViewport(size: { width: number }): void } }).happyDOM.setViewport({ width })

describe('LabInputs', () => {
  beforeEach(() => widthOf(800))
  it('is away from the picture of a wide screen until the player\'s button shows it, and can be put away again', async () => {
    widthOf(1440)
    const w = mount(LabInputs, { props: { inputs: ALL, inPlayer: true } })
    expect(w.classes()).toContain('hidden')
    expect(w.find('output').exists()).toBe(false)
    await w.setProps({ shown: true })
    expect(w.classes()).toContain('absolute')
    expect(w.find('output').exists()).toBe(true)
    await w.get('[data-test="lab-inputs-fold"]').trigger('click')
    expect(w.emitted('fold')).toEqual([[false]])
  })
  it('keeps a small button on the picture of a wide screen where there is no player', async () => {
    widthOf(1440)
    const w = mount(LabInputs, { props: { inputs: ALL } })
    await w.get('[data-test="lab-inputs-fold"]').trigger('click')
    expect(w.emitted('fold')).toEqual([[true]])
  })
  it('shows each with its words, its value and its unit, as text', () => {
    const w = mount(LabInputs, { props: { inputs: ALL } })
    expect(w.get('output').text()).toBe('12.0 m/s')
    expect(w.get('input[type="range"]').attributes()).toMatchObject({ min: '0', max: '40', step: '0.5', 'aria-valuetext': '12.0 m/s' })
    expect(w.findAll('option').map((o) => o.text())).toEqual(['<b>calm</b>', 'storm'])
    expect(w.find('b').exists()).toBe(false)
  })
  it('names the slider and not the figure beside it', () => {
    const w = mount(LabInputs, { props: { inputs: ALL } })
    expect(w.get('label').attributes('for')).toBe(w.get('input[type="range"]').attributes('id'))
  })

  it('says what was moved and pressed', async () => {
    const w = mount(LabInputs, { props: { inputs: ALL } })
    await w.get('input[type="range"]').setValue('20.5')
    await w.get('select').setValue('<b>calm</b>')
    await w.get('[role="switch"]').setValue(false)
    await w.findAll('button').find((b) => b.text() === 'Strike')!.trigger('click')
    expect(w.emitted('set')).toEqual([['0', 20.5], ['1', '<b>calm</b>'], ['2', false]])
    expect(w.emitted('press')).toEqual([['3']])
  })
  it('offers to let the scene move the camera only where it would, off at first', async () => {
    const w = mount(LabInputs, { props: { inputs: ALL } })
    expect(w.find('[data-test="lab-camera-follows"]').exists()).toBe(false)
    await w.setProps({ camera: false })
    await w.get('[data-test="lab-camera-follows"] input').setValue(true)
    expect(w.emitted('camera')).toEqual([[true]])
  })
  it('offers the marks over a scene only where it has any, off at first', async () => {
    const w = mount(LabInputs, { props: { inputs: ALL } })
    expect(w.find('[data-test="lab-marks-shown"]').exists()).toBe(false)
    await w.setProps({ marks: false })
    await w.get('[data-test="lab-marks-shown"] input').setValue(true)
    expect(w.emitted('marks')).toEqual([[true]])
  })
  it('offers the way back only once something was moved', async () => {
    const w = mount(LabInputs, { props: { inputs: ALL } })
    expect(w.find('[data-test="lab-inputs-reset"]').exists()).toBe(false)
    await w.setProps({ inputs: [{ ...ALL[0]!, value: 3 }, ...ALL.slice(1)] })
    await w.get('[data-test="lab-inputs-reset"]').trigger('click')
    expect(w.emitted('reset')).toHaveLength(1)
  })
  it('has nothing to fold under the picture of a narrow window, and lies over a full screen', async () => {
    const w = mount(LabInputs, { props: { inputs: ALL } })
    expect(w.find('[data-test="lab-inputs-fold"]').exists()).toBe(false)
    await w.setProps({ full: true })
    expect(w.find('output').exists()).toBe(false)
    expect(w.find('[data-test="lab-inputs-fold"]').exists()).toBe(true)
  })
  it('has a small button of its own on a phone only where there is no player to hold one', async () => {
    const w = mount(LabInputs, { props: { inputs: ALL } })
    const own = w.get('[data-test="lab-inputs-toggle"]')
    expect(own.classes()).toContain('sm:hidden')
    await own.trigger('click')
    expect(w.emitted('fold')).toEqual([[true]])
    await w.setProps({ inPlayer: true })
    expect(w.find('[data-test="lab-inputs-toggle"]').exists()).toBe(false)
  })
  it('is away on a phone until the player\'s button shows it', async () => {
    const w = mount(LabInputs, { props: { inputs: ALL, inPlayer: true } })
    expect(w.classes()).toContain('max-sm:hidden')
    await w.setProps({ shown: true })
    expect(w.classes()).not.toContain('max-sm:hidden')
  })
})

/** What the panel says when an action of it is pressed on a screen so wide. */
async function press(width: number) {
  widthOf(width)
  const panel = mount(LabInputs, { props: { inputs: ALL, shown: true, inPlayer: true } })
  await panel.findAll('button').find((b) => b.text() === 'Strike')!.trigger('click')
  const { press: pressed, fold } = panel.emitted()
  return { pressed, fold }
}

describe('the inputs of an experiment on a phone', () => {
  const wide = window.innerWidth
  afterEach(() => widthOf(wide))
  it('fold away once an action is pressed, so that what it does is seen', async () => {
    expect(await press(390)).toEqual({ pressed: [['3']], fold: [[false]] })
  })
  it('stay where they are on a wider screen', async () => {
    expect(await press(1440)).toEqual({ pressed: [['3']], fold: undefined })
  })
})
