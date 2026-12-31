import { Scene } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { splashesOn } from '../../../lab/water/splash'
import type { LabStage } from '../../../types/lab'

const made = vi.hoisted(() => ({ emit: vi.fn(), clear: vi.fn() }))
vi.mock('../../../lab/looks/particles', () => ({ particles: () => made }))

function water() {
  let frame = (_dt: number, _time: number) => {}
  const stage = { scene: new Scene(), onFrame: (f: typeof frame) => { frame = f } } as unknown as LabStage
  return { ...splashesOn(stage), run: (time: number) => frame(0.1, time) }
}
const AT = { x: 1, y: 0, z: 2, speed: 8, radius: 0.5 }

describe('the splash of what comes into water', () => {
  it('has no ring before anything came in', () => {
    // A Vector4 begins with w = 1, which drew a ring at the middle.
    for (const ring of water().rings) expect(ring.toArray()).toEqual([0, 0, 0, 0])
  })
  it('throws drops and leaves a ring where it came in, and takes both away at Start again', () => {
    const { rings, splash, run } = water()
    run(3)
    splash(AT)
    expect(made.emit).toHaveBeenCalled()
    expect(rings[0]!.toArray()).toEqual([1, 2, 3, 0.5])
    run(0)
    expect(rings[0]!.toArray()).toEqual([0, 0, 0, 0])
    expect(made.clear).toHaveBeenCalled()
  })
  it('does nothing for what is no speed or width', () => {
    const { rings, splash } = water()
    for (const bad of [{ speed: 0 }, { radius: 0 }, { x: NaN }]) splash({ ...AT, ...bad })
    expect(rings[0]!.w).toBe(0)
  })
  it('throws up no more for a crowd of things at once, and again a moment later', () => {
    const { splash, run } = water()
    run(1)
    for (let i = 0; i < 4; i++) splash(AT)
    made.emit.mockClear()
    splash(AT)
    expect(made.emit).not.toHaveBeenCalled()
    run(1.3)
    splash(AT)
    expect(made.emit).toHaveBeenCalled()
  })
})
