import { type Mesh, PerspectiveCamera, Scene, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { strike } from '../../lab/strike'
import type { LabFrameClock, LabSceneShares, LabStage, LabStep } from '../../types/lab'
import type { LabStrikeOptions } from '../../types/labStrike'

vi.mock('../../lab/noise', () => ({ noisePicture: () => null }))

function scene(options: LabStrikeOptions = {}) {
  const steps: LabStep[] = []
  const restarts: (() => void)[] = []
  const camera = new PerspectiveCamera()
  camera.position.set(0, 50, 100)
  const flights: Vector3[] = []
  const stage = {
    scene: new Scene(), camera, sun: null, controls: { target: new Vector3(), update() {} },
    onFrame: (step: LabStep) => { steps.push(step) }, fly: (to: Vector3) => { flights.push(to.clone()); camera.position.copy(to) },
  } as unknown as LabStage
  const city = { hit: vi.fn(() => [] as unknown[]), crater: vi.fn(() => true), burn: vi.fn(), ground: { heightAt: () => 0 } }
  const sky = { change: vi.fn(), reset: vi.fn() }
  Object.assign(stage.scene.userData, { metre: 0.1, city, sky } as unknown as LabSceneShares)
  const out = strike(stage, options, { beforeRestart: (run: () => void) => { restarts.push(run) } } as unknown as LabFrameClock)
  let time = 0
  const run = (seconds: number) => { for (let t = 0; t < seconds - 1e-9; t += 1 / 30) { time += 1 / 30; for (const s of steps) s(1 / 30, time) } }
  return { stage, out, run, city, sky, camera, flights, restart: () => { for (const r of restarts) r() } }
}

describe('fx.strike', () => {
  it('lets a meteor fall before it strikes, and a bomb goes off at once', () => {
    const fallen = scene({ meteor: { diameter: 100 } })
    fallen.out.go()
    fallen.run(1)
    expect(fallen.city.crater).not.toHaveBeenCalled()
    fallen.run(2)
    expect(fallen.city.crater).toHaveBeenCalledTimes(1)
    const bomb = scene({ kilotons: 1000 })
    bomb.out.go()
    expect(bomb.city.crater).toHaveBeenCalledTimes(1)
  })
  it('brings the front out to what it flattens, in the units of the scene', () => {
    const s = scene({ kilotons: 1000 })
    s.out.go()
    s.run(12)
    const widest = Math.max(...(s.city.hit.mock.calls as unknown as number[][]).map((c) => c[2]!))
    expect(widest).toBeCloseTo(s.out.size.windows * 0.1, -1)
    expect(s.out.going).toBe(false)
  })
  it('draws the camera farther back for every larger one', () => {
    const off = (given: LabStrikeOptions) => { const s = scene(given); s.out.go(); return s.flights[0]!.length() }
    const all = [off({ kilotons: 15 }), off({ kilotons: 475 }), off({ meteor: { diameter: 100 } }), off({ meteor: { diameter: 500 } }), off({ meteor: { diameter: 1000 } })]
    for (let i = 1; i < all.length; i++) expect(all[i]!).toBeGreaterThan(all[i - 1]! * 1.05)
  })
  it('puts the sky and the camera back at Start again', () => {
    const s = scene({ kilotons: 1000 })
    const home = s.camera.position.clone()
    s.out.go()
    s.run(3)
    s.restart()
    expect(s.sky.reset).toHaveBeenCalled()
    expect(s.camera.position.distanceTo(home)).toBeLessThan(1e-6)
    expect(s.out.going).toBe(false)
  })
  it('never thins the air so much that the edge of the drawn land shows', () => {
    const s = scene({ meteor: { diameter: 1000 } })
    s.out.go()
    s.run(3)
    const wider = (s.stage.scene.userData as { seesFar?: number }).seesFar
    expect(wider).toBeGreaterThan(1)
    expect(wider).toBeLessThanOrEqual(7)
  })
  it('shakes the camera when the front gets to it, and leaves it where it was once it is by', () => {
    const s = scene({ kilotons: 1000 })
    s.out.go()
    const places: number[] = []
    for (let i = 0; i < 420; i++) { s.run(1 / 30); places.push(s.camera.position.y) }
    const still = places[places.length - 1]!
    expect(Math.max(...places.map((y) => Math.abs(y - still)))).toBeGreaterThan(0)
    expect(places.slice(-30).every((y) => Math.abs(y - still) < 1e-6)).toBe(true)
  })
  it('puts the camera back exactly when Start again comes in the middle of the shaking', () => {
    const s = scene({ kilotons: 1000 })
    const home = s.camera.position.clone()
    s.out.go()
    const eye = s.flights[0]!
    for (let i = 0; i < 420 && s.camera.position.distanceTo(eye) < 1e-6; i++) s.run(1 / 30)
    expect(s.camera.position.distanceTo(eye)).toBeGreaterThan(1e-6)
    s.restart()
    expect(s.camera.position.distanceTo(home)).toBeLessThan(1e-6)
  })
  it('shows the falling rock also when the size a page gave is no number', () => {
    const s = scene({ meteor: { diameter: Number.NaN } })
    s.out.go()
    const rock = s.stage.scene.children.find((o) => ((o as Mesh).material as { emissiveIntensity?: number } | undefined)?.emissiveIntensity === 2.6)!
    expect(rock.visible).toBe(true)
    expect(rock.scale.x).toBeGreaterThan(0)
  })
  it('says what a given bomb reaches', () => {
    const s = scene()
    s.out.set({ bomb: 'Tsar Bomba, 1961 (50 Mt)' })
    expect(s.out.size.kilotons).toBe(50_000)
    expect(s.out.words).toContain('50 megatons')
  })
})
