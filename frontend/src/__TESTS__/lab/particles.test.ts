import { PerspectiveCamera, Scene } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { particles, widthOf } from '../../lab/particles'
import type { LabFlow, LabStage, LabStep } from '../../types/lab'

vi.mock('../../lab/noise', () => ({ noisePicture: () => null }))

describe('the width of a puff', () => {
  it('grows by its own size over its life, however long that is', () => {
    expect(widthOf(0.3, 1.8, 0)).toBeCloseTo(0.6)
    expect(widthOf(0.3, 1.8, 1)).toBeCloseTo(1.68)
    expect(widthOf(0.3, 0, 1)).toBeCloseTo(0.6)
  })
  it('never turns inside out when it shrinks', () => {
    expect(widthOf(0.3, -2, 1)).toBeGreaterThan(0)
  })
})

describe('puffs in moving air', () => {
  const cloud = (flow?: LabFlow) => {
    let move: LabStep = () => {}
    const stage = { scene: new Scene(), camera: new PerspectiveCamera(), sun: null, onFrame: (step: LabStep) => { move = step } } as unknown as LabStage
    const puffs = particles(stage, { max: 10, turbulence: 0, flow })
    puffs.emit({ position: [0, 0, 0], life: Infinity })
    for (let t = 0; t < 2; t += 1 / 60) move(1 / 60, t)
    const at = puffs.mesh.geometry.attributes.position!
    return { puffs, move, place: [at.getX(0), at.getY(0), at.getZ(0)] as const }
  }
  it('go where the air goes', () => {
    const [x, y] = cloud(() => [3, 0, 0]).place
    expect(x).toBeGreaterThan(4.5)
    expect(x).toBeLessThan(6)
    expect(y).toBeCloseTo(0)
  })
  it('rise by themselves without it', () => {
    expect(cloud().place[1]).toBeGreaterThan(0.2)
  })
  it('are gone after clear', () => {
    const { puffs, move } = cloud()
    puffs.clear()
    move(1 / 60, 3)
    expect(puffs.alive).toBe(0)
  })
})
