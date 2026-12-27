import { Mesh, MeshBasicMaterial, BoxGeometry, PerspectiveCamera, Scene, Vector3 } from 'three'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ownerMoves, watchListeners } from '../../lab/ownerMoves'

function setUp(at: [number, number, number] = [0, 10, 10]) {
  const canvas = document.createElement('canvas')
  document.body.append(canvas)
  canvas.getBoundingClientRect = () => ({ left: 0, top: 0, width: 200, height: 100 }) as DOMRect
  const scene = new Scene()
  const camera = new PerspectiveCamera(45, 2, 0.05, 5000)
  camera.position.set(...at)
  const controls = { target: new Vector3(), enabled: true, enablePan: true, screenSpacePanning: true, minDistance: 0.02, mouseButtons: { LEFT: 0, MIDDLE: 1, RIGHT: 2 }, touches: { ONE: 0, TWO: 2 } }
  camera.lookAt(controls.target)
  const floor = { free: false, topAt: (x: number): number | null => x }
  const [take, wake] = [vi.fn(), vi.fn()]
  const moves = ownerMoves({ scene, camera, controls, canvas }, { floor, take, wake, flat: () => false, reset: vi.fn(), dolly: vi.fn() })
  const key = (type: string, name: string, more = {}) => { const e = new KeyboardEvent(type, { key: name, bubbles: true, cancelable: true, ...more }); canvas.dispatchEvent(e); return e }
  return { canvas, scene, camera, controls, floor, moves, take, wake, key }
}
beforeEach(() => watchListeners())
afterEach(() => { document.body.innerHTML = '' })

describe('the owner moves the camera of a stage', () => {
  it('walks over the ground while a key is held, at a speed that suits the view, and follows the rise of the land', () => {
    const e = setUp()
    e.floor.topAt = () => 0
    expect(e.key('keydown', 'w').defaultPrevented).toBe(true)
    e.moves.step(0.5)
    expect(e.controls.target.z).toBeLessThan(-2)
    expect(e.controls.target.y).toBe(0)
    expect(e.camera.position.y).toBe(10)
    expect(e.take).toHaveBeenCalled()
    e.key('keyup', 'w')
    const z = e.controls.target.z
    e.moves.step(0.5)
    expect(e.controls.target.z).toBe(z)
    e.floor.topAt = (x) => x
    e.key('keydown', 'ArrowRight')
    e.moves.step(0.1)
    expect(e.controls.target.x).toBeGreaterThan(0)
    expect(e.controls.target.y).toBeCloseTo(e.controls.target.x)
  })
  it('flies the way it looks once it is set free, also down', () => {
    const e = setUp()
    e.floor.free = true
    e.key('keydown', 'ArrowUp')
    e.moves.step(0.1)
    expect(e.camera.position.y).toBeLessThan(10)
    expect(e.controls.target.y).toBeLessThan(0)
  })
  it('lets go of all keys when the picture is left, and takes none that belongs to a shortcut', () => {
    const e = setUp()
    e.key('keydown', 'd')
    e.canvas.dispatchEvent(new Event('blur'))
    e.moves.step(0.1)
    expect(e.controls.target.x).toBe(0)
    expect(e.key('keydown', 'd', { ctrlKey: true }).defaultPrevented).toBe(false)
    e.moves.step(0.1)
    expect(e.controls.target.x).toBe(0)
  })
  it('leaves the keys and the double press to a page that listens for them itself', () => {
    const e = setUp()
    // By addEventListener it is seen in a browser (e2e/lab.visual.spec.ts): here each kind of element has one of its own.
    e.canvas.onkeydown = () => {}
    expect(e.key('keydown', 'w').defaultPrevented).toBe(false)
    e.moves.step(0.1)
    expect(e.controls.target.z).toBe(0)
    e.scene.add(new Mesh(new BoxGeometry(4, 4, 4), new MeshBasicMaterial()))
    e.canvas.onclick = () => {}
    e.canvas.dispatchEvent(new MouseEvent('dblclick', { clientX: 100, clientY: 50, bubbles: true }))
    expect(e.moves.travels).toBe(false)
  })
  it('goes to what is pressed twice, softly and by the real time, and stops for the hand', () => {
    const e = setUp()
    const thing = new Mesh(new BoxGeometry(2, 2, 2), new MeshBasicMaterial())
    e.scene.add(thing)
    e.canvas.dispatchEvent(new MouseEvent('dblclick', { clientX: 100, clientY: 50, bubbles: true }))
    expect(e.moves.travels).toBe(true)
    e.moves.step(0.1)
    const part = e.camera.position.length()
    expect(part).toBeLessThan(Math.hypot(10, 10))
    for (let i = 0; i < 20; i++) e.moves.step(0.1)
    expect(e.moves.travels).toBe(false)
    expect(e.controls.target.length()).toBeLessThan(2)
    expect(e.camera.position.distanceTo(e.controls.target)).toBeLessThan(Math.hypot(10, 10) / 2)
    e.moves.go(new Vector3(5, 5, 5), new Vector3())
    e.moves.stop()
    expect(e.moves.travels).toBe(false)
  })
  it('drags along the ground when it looks down on one, and in the picture otherwise', () => {
    const e = setUp()
    const drag = () => {
      e.canvas.dispatchEvent(new PointerEvent('pointerdown', { button: 2, pointerId: 1, bubbles: true }))
      const how = e.controls.screenSpacePanning
      window.dispatchEvent(new PointerEvent('pointerup', { button: 2, pointerId: 1, bubbles: true }))
      return how
    }
    expect(drag()).toBe(false)
    expect(e.controls.screenSpacePanning).toBe(true)
    e.floor.topAt = () => null
    expect(drag()).toBe(true)
    e.floor.topAt = () => 0
    e.camera.position.set(0, 0.5, 10)
    e.camera.lookAt(0, 0, 0)
    expect(drag()).toBe(true)
  })
})
