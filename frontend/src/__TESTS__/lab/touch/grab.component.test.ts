import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, Mesh, MeshBasicMaterial, PerspectiveCamera, PlaneGeometry, ShaderMaterial, Vector2, Vector3 } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { worldOf } from '../../../lab/physics/world'
import { grabbing, speedTo } from '../../../lab/touch/grab'
import { pressesOf } from '../../../lab/touch/press'
import { touchOf } from '../../../lab/touch/touch'
import type { LabFrameClock, LabPress } from '../../../types/lab'
import { labStage } from '../../helpers/labStage'

let engine: Promise<typeof RAPIER>
beforeAll(async () => { engine = RAPIER.init().then(() => RAPIER); await engine })

const placeOf = (x: number, y: number) => new Vector2(x, y)
/** The places of these events are those of the picture, -1 to 1. */
const point = (canvas: HTMLElement, type: string, x: number, y: number, id = 1) => {
  canvas.dispatchEvent(Object.assign(new Event(type), { clientX: x, clientY: y, pointerId: id, button: 0, pointerType: 'mouse' }))
}

async function room(fixed = false) {
  const camera = new PerspectiveCamera(45, 1, 0.1, 100)
  camera.position.set(0, 1, 10)
  camera.lookAt(0, 1, 0)
  camera.updateMatrixWorld()
  const { stage, run } = labStage({ camera, controls: { target: new Vector3(), enabled: true } })
  const world = worldOf(engine, stage, {}, undefined, { reportError: vi.fn() })
  await engine
  await null
  world.floor(0)
  const mesh = new Mesh(new BoxGeometry(1, 1, 1), new MeshBasicMaterial())
  mesh.position.set(0, 1, 0)
  const box = world.add(mesh, { material: 'wood', fixed })
  run(0.05)
  const canvas = document.createElement('canvas')
  const goOn = vi.fn()
  const stop = grabbing(stage, canvas, { find: touchOf(stage).find, placeOf, goOn })
  return { stage, world, box, run, canvas, goOn, stop }
}

describe('the hand', () => {
  it('goes to where it is held, slower with what is heavy, never past it and never faster than can be thrown', () => {
    const far = new Vector3(1, 0, 0)
    expect(speedTo(far, 0, 1, 1 / 60).x).toBeGreaterThan(speedTo(far, 2000, 1, 1 / 60).x * 3)
    expect(speedTo(far, 0, 1, 0.5).x * 0.5).toBeLessThanOrEqual(1)
    expect(speedTo(new Vector3(1e6, 0, 0), 0, 0.1, 1 / 60).length()).toBeLessThan(3)
  })
  it('carries a loose thing, off which the view then keeps, and throws it when it lets go', async () => {
    const { stage, box, run, canvas, goOn } = await room()
    point(canvas, 'pointerdown', 0, 0)
    expect([stage.controls.enabled, goOn.mock.calls.length]).toEqual([false, 1])
    point(canvas, 'pointermove', 0, 0.5)
    run(1.5)
    expect(box.position.y).toBeGreaterThan(2.7)
    // Still in the hand, it does not fall.
    const high = box.position.y
    run(1)
    expect(box.position.y).toBeCloseTo(high, 1)
    point(canvas, 'pointermove', 0.7, 0.6)
    run(0.05)
    point(canvas, 'pointerup', 0.7, 0.6)
    expect(stage.controls.enabled).toBe(true)
    expect(box.speed.x).toBeGreaterThan(4)
    run(4)
    expect(box.position.y).toBeLessThan(1)
    expect(box.position.x).toBeGreaterThan(3)
  })
  it('leaves the view to a press beside it, on what is fixed, and once it is switched off', async () => {
    const loose = await room()
    point(loose.canvas, 'pointerdown', 0.9, 0.9)
    expect(loose.stage.controls.enabled).toBe(true)
    loose.stop()
    point(loose.canvas, 'pointerdown', 0, 0)
    expect(loose.stage.controls.enabled).toBe(true)
    const fast = await room(true)
    point(fast.canvas, 'pointerdown', 0, 0)
    expect(fast.stage.controls.enabled).toBe(true)
  })
  it('lets go for a second finger, and of what was fixed meanwhile', async () => {
    const { stage, box, run, canvas } = await room()
    point(canvas, 'pointerdown', 0, 0)
    point(canvas, 'pointerdown', 0.3, 0, 2)
    expect(stage.controls.enabled).toBe(true)
    point(canvas, 'pointerup', 0, 0)
    point(canvas, 'pointerup', 0, 0, 2)
    point(canvas, 'pointerdown', 0, box.position.y / 5 - 0.2)
    expect(stage.controls.enabled).toBe(false)
    box.hold()
    run(0.05)
    expect(stage.controls.enabled).toBe(true)
  })
})

describe('a press a page listens for', () => {
  const pressed = () => {
    const camera = new PerspectiveCamera(45, 1, 0.1, 100)
    camera.position.set(0, 1, 10)
    camera.lookAt(0, 1, 0)
    const { stage, scene } = labStage({ camera })
    const canvas = document.createElement('canvas')
    const clock = { time: 0, playing: false, seeking: false, look: vi.fn(), beforeRestart() {} } as unknown as LabFrameClock
    const presses = pressesOf(canvas, { find: touchOf(stage, clock).find, placeOf, wake: vi.fn() }, clock)
    const told: LabPress[] = []
    presses.add((p) => { told.push(p) })
    const tap = () => { point(canvas, 'pointerdown', 0, 0); point(canvas, 'pointerup', 0, 0) }
    return { scene, told, tap, clock, presses }
  }
  it('is told what is there and where, and time begins', () => {
    const { scene, told, tap, clock } = pressed()
    const mesh = new Mesh(new BoxGeometry(2, 2, 2), new MeshBasicMaterial())
    scene.add(mesh)
    tap()
    expect(told[0]).toMatchObject({ on: 'object', object: mesh, thing: null, index: null })
    expect(told[0]!.at.z).toBeCloseTo(1)
    expect(clock.playing).toBe(true)
  })
  it('finds the ground that is only a setting, and no sky behind it', () => {
    const { scene, told, tap } = pressed()
    const sky = new Mesh(new PlaneGeometry(50, 50), new ShaderMaterial())
    sky.position.z = -5
    sky.userData.backdrop = true
    scene.add(sky)
    tap()
    expect(told).toEqual([])
    const ground = new Mesh(new PlaneGeometry(50, 50), new MeshBasicMaterial())
    ground.position.z = -8
    ground.userData.backdrop = true
    scene.add(ground)
    tap()
    expect(told[0]!.object).toBe(ground)
  })
  it('hears none while a tool of the picture takes the taps', () => {
    const { scene, told, tap, presses } = pressed()
    scene.add(new Mesh(new BoxGeometry(2, 2, 2), new MeshBasicMaterial()))
    presses.take(true)
    tap()
    presses.take(false)
    expect(told).toEqual([])
    tap()
    expect(told).toHaveLength(1)
  })
})
