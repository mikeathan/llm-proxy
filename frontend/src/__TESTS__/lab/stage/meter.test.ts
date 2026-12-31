import { describe, expect, it } from 'vitest'
import { meterOf } from '../../../lab/stage/meter'

describe('how fast a scene is drawn', () => {
  it('is said twice a second, with how sharp', () => {
    const meter = meterOf()
    const said: string[] = []
    meter.watch((words) => said.push(words))
    expect(said).toEqual(['Move the view to measure'])
    for (let i = 0; i < 31; i++) meter.timed(20, 1.5, 2)
    expect(said[said.length - 1]).toBe('50 pictures a second · sharpness 1.5 of 2')
    expect(said).toHaveLength(2)
  })
  it('leaves out a pause, and says no more once nobody looks', () => {
    const meter = meterOf()
    const said: string[] = []
    const stop = meter.watch((words) => said.push(words))
    meter.timed(5000, 2, 2)
    for (let i = 0; i < 30; i++) meter.timed(20, 2, 2)
    expect(said[said.length - 1]).toBe('50 pictures a second · sharpness 2 of 2')
    stop()
    for (let i = 0; i < 30; i++) meter.timed(40, 2, 2)
    expect(said).toHaveLength(2)
  })
})
