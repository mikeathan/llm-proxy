import { PerspectiveCamera, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { holding, keepWhileRun, sceneCameraOf } from '../../../lab/camera/hold'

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

describe('a scene that moves the camera by itself', () => {
  const made = () => {
    const [said, stopped] = [[] as object[], { times: 0 }]
    const view = sceneCameraOf(() => { stopped.times++ }, (message) => { said.push(message) })
    const told = (follow: unknown, source: unknown = window.parent) => window.dispatchEvent(new MessageEvent('message', { data: { type: 'lab-camera', follow }, source: source as Window }))
    return { view, said, stopped, told }
  }

  it('is kept off it until the owner lets it, and stopped when the owner takes that back', () => {
    const { view, stopped, told } = made()
    expect(view.stays).toBe(true)
    told(true)
    expect(view.stays).toBe(false)
    told(false)
    expect([view.stays, stopped.times]).toEqual([true, 1])
  })
  it('hears only the page round the frame', () => {
    const { view, told } = made()
    told(true, null)
    expect(view.stays).toBe(true)
  })
  it('says once that it tried, for the page to show the switch', () => {
    const { view, said } = made()
    view.tried()
    view.tried()
    expect(said).toEqual([{ type: 'lab-camera' }])
  })
  it('may move it for what the owner chose', () => {
    const { view } = made()
    view.asked(() => expect(view.stays).toBe(false))
    expect(view.stays).toBe(true)
  })
  it('is told apart from a step that leaves the view as it was', () => {
    const [camera, target] = [new PerspectiveCamera(), new Vector3()]
    expect(holding(camera, target, true, () => {})).toBe(false)
    expect(holding(camera, target, true, move(camera, target))).toBe(true)
  })
})

describe('a travel the owner chose, and the switch', () => {
  it('knows what runs for a choice, and makes the last travel again when the scene is let', () => {
    let resumed = 0
    const view = sceneCameraOf(() => {}, () => {}, () => { resumed++ })
    const told = (follow: boolean) => window.dispatchEvent(new MessageEvent('message', { data: { type: 'lab-camera', follow }, source: window.parent as Window }))
    view.asked(() => expect(view.asking).toBe(true))
    expect(view.asking).toBe(false)
    told(true)
    told(true)
    expect(resumed).toBe(1)
    told(false)
    told(true)
    expect(resumed).toBe(2)
  })
})

describe('what the scene does by itself while an input runs', () => {
  it('is not what the owner asked for', () => {
    const view = sceneCameraOf(() => {}, () => {})
    view.asked(() => {
      expect(view.stays).toBe(false)
      view.byItself(() => expect([view.stays, view.asking]).toEqual([true, false]))
      expect(view.stays).toBe(false)
    })
  })
})
