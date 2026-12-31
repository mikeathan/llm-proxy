import { Mesh, Scene, SpotLight, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { beam } from '../../../lab/sky/beam'
import type { LabBeamOptions, LabStage, LabStep } from '../../../types/lab'

function shine(options: LabBeamOptions) {
  const steps: LabStep[] = []
  const scene = new Scene()
  const b = beam({ scene, onFrame: (s: LabStep) => { steps.push(s) } } as unknown as LabStage, options)
  const way = () => { scene.updateMatrixWorld(true); return new Vector3(0, 1, 0).transformDirection(b.mesh.matrixWorld) }
  return { b, scene, way, run: (t: number) => { for (const s of steps) s(0.1, t) } }
}
const dense = (m: Mesh) => (m.material as unknown as { uniforms: { dense: { value: number } } }).uniforms.dense.value

describe('fx.beam', () => {
  it('goes from its place to another, or in a direction', () => {
    expect(shine({ at: [0, 5, 0], to: [10, 5, 0] }).way().distanceTo(new Vector3(1, 0, 0))).toBeLessThan(1e-6)
    const { b, way } = shine({ at: [0, 5, 0], direction: [0, -2, 0] })
    expect(way().y).toBeCloseTo(-1)
    b.aim([4, 5, 0])
    expect(way().x).toBeCloseTo(1)
  })
  it('turns by the time of the scene, so that it begins anew with it', () => {
    const { way, run } = shine({ direction: [1, 0, 0], turns: 8 })
    run(2)
    expect(way().z).toBeCloseTo(-1)
    run(0)
    expect(way().x).toBeCloseTo(1)
  })
  it('is seen more in rain and dust', () => {
    const { b, scene, run } = shine({})
    run(0)
    const clear = dense(b.mesh)
    scene.userData.murk = 1
    run(1)
    expect(dense(b.mesh)).toBeGreaterThan(clear * 1.5)
  })
  it('goes dark with its power, and lights what it falls on only when it is to', () => {
    const { b, run } = shine({ lights: true, power: 1 })
    const lamp = b.group.children.find((o) => o instanceof SpotLight) as SpotLight
    run(0)
    expect(lamp.intensity).toBeGreaterThan(0)
    b.power = 0
    run(0.1)
    expect([lamp.intensity, b.mesh.visible]).toEqual([0, false])
    expect(shine({ lights: false }).b.group.children.some((o) => o instanceof SpotLight)).toBe(false)
  })
})
