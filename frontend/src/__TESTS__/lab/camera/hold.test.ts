import { PerspectiveCamera, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { holding, keepWhileRun } from '../../../lab/camera/hold'

const move = (camera: PerspectiveCamera, target: Vector3) => () => {
  camera.position.set(9, 9, 9)
  camera.lookAt(5, 0, 0)
  camera.zoom = 3
  target.set(5, 0, 0)
}
const view = (camera: PerspectiveCamera, target: Vector3) => [...camera.position.toArray(), ...camera.quaternion.toArray(), camera.zoom, ...target.toArray()]

describe('a view that is held', () => {
  it('is where it was after a step of the page that moved it', () => {
    const [camera, target] = [new PerspectiveCamera(), new Vector3(1, 2, 3)]
    camera.position.set(4, 5, 6)
    const before = view(camera, target)
    holding(camera, target, true, move(camera, target))
    expect(view(camera, target)).toEqual(before)
  })
  it('is moved by the page where it is not held', () => {
    const [camera, target] = [new PerspectiveCamera(), new Vector3()]
    holding(camera, target, false, move(camera, target))
    expect(camera.position.toArray()).toEqual([9, 9, 9])
    expect(target.toArray()).toEqual([5, 0, 0])
  })
})

describe('what runs for an input, or at a restart', () => {
  it('is kept off every held view', () => {
    const [camera, target] = [new PerspectiveCamera(), new Vector3()]
    keepWhileRun((run) => holding(camera, target, true, run))
    keepWhileRun((run) => run())
    ;(globalThis as unknown as { labHold: (run: () => void) => void }).labHold(move(camera, target))
    expect(camera.position.toArray()).toEqual([0, 0, 0])
    delete (globalThis as { labHold?: unknown }).labHold
  })
})
