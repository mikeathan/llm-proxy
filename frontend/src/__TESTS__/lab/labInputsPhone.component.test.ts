import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import LabInputs from '../../components/lab/LabInputs.vue'
import type { LabInput } from '../../types/labFrame'

const inputs = [{ id: '0', kind: 'button', label: 'Start wave' }] as LabInput[]
const widthOf = (width: number) => (window as unknown as { happyDOM: { setViewport(size: { width: number }): void } }).happyDOM.setViewport({ width })
const wide = window.innerWidth
afterEach(() => widthOf(wide))

async function press(width: number) {
  widthOf(width)
  const panel = mount(LabInputs, { props: { inputs, shown: true, inPlayer: true } })
  await panel.findAll('button').find((b) => b.text() === 'Start wave')!.trigger('click')
  const { press: pressed, fold } = panel.emitted()
  return { pressed, fold }
}

describe('the inputs of an experiment on a phone', () => {
  it('fold away once an action is pressed, so that what it does is seen', async () => {
    expect(await press(390)).toEqual({ pressed: [['0']], fold: [[false]] })
  })
  it('stay where they are on a wider screen', async () => {
    expect(await press(1440)).toEqual({ pressed: [['0']], fold: undefined })
  })
})
