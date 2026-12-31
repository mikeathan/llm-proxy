import { BoxGeometry, type Color, Mesh, MeshStandardMaterial, PointLight, SRGBColorSpace, Vector3 } from 'three'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { burst, cloudOf } from '../../../lab/burst/burst'
import type { LabFrameClock, LabSceneShares } from '../../../types/lab'
import type { LabBurstOptions } from '../../../types/lab/burst'
import { labStage } from '../../helpers/labStage'

vi.mock('../../../lab/looks/noise', () => ({ noisePicture: () => null }))
beforeEach(() => { vi.spyOn(Math, 'random').mockImplementation(chance()) })

function chance() {
  let s = 7
  return () => { s = (s * 16807) % 2147483647; return s / 2147483647 }
}
function scene(options: LabBurstOptions = {}, shares: Partial<LabSceneShares> = {}) {
  const restarts: (() => void)[] = []
  const { stage, run: pass } = labStage()
  Object.assign(stage.scene.userData, shares)
  const out = burst(stage, options, { beforeRestart: (run: () => void) => { restarts.push(run) } } as unknown as LabFrameClock)
  const run = (seconds: number, seen = () => {}) => { for (let t = 0; t < seconds - 1e-9; t += 1 / 60) { pass(1 / 60); seen() } }
  const places = () => {
    const a = (out.mesh as unknown as { instanceMatrix: { array: Float32Array }; count: number })
    return Array.from({ length: a.count }, (_v, i) => new Vector3().fromArray(a.instanceMatrix.array, i * 16 + 12))
  }
  const highest = (seconds: number) => { let top = -Infinity; run(seconds, () => { for (const p of places()) top = Math.max(top, p.y) }); return top }
  const light = () => { let sum = 0; stage.scene.traverse((o) => { if (o instanceof PointLight) sum += o.intensity }); return sum }
  return { scene: stage.scene, out, run, places, highest, light, restart: () => { for (const r of restarts) r() } }
}

describe('the colour of what hangs in the air', () => {
  const own = ['#857c73', '#a0968b', '#bab0a4']
  const bright = (c: Color) => c.getHSL({ h: 0, s: 0, l: 0 }, SRGBColorSpace).l
  it('is that of the stuff, paler: dark rock makes grey ash and not a black shape', () => {
    for (const rock of ['#000000', '#1a1614', '#3f3a36']) for (const c of cloudOf(rock, own)) expect(bright(c)).toBeGreaterThan(0.28)
  })
  it('is as it was asked where that is not darker, and the usual where nothing was', () => {
    expect(cloudOf('#eef3f5', own).map((c) => c.getHexString())).toEqual(Array(3).fill('eef3f5'))
    expect(cloudOf(undefined, own).map((c) => `#${c.getHexString()}`)).toEqual(own)
  })
})

describe('a burst', () => {
  it('throws what it throws about as high as it was asked to, whatever the gravity of the scene', () => {
    for (const shares of [{}, { gravity: 9.8 }, { gravity: 0.9, metre: 0.1 }]) {
      const s = scene({ height: 20 }, shares)
      s.out.go()
      const top = s.highest(5)
      expect(top).toBeGreaterThan(15)
      expect(top).toBeLessThan(23)
    }
  })
  it('gets higher with more power', () => {
    const at = (power: number) => { const s = scene({ height: 20 }); s.out.go(power); return s.highest(5) }
    expect(at(0.4)).toBeLessThan(at(1) * 0.6)
  })
  it('flashes, and is dark again soon after', () => {
    const s = scene({ height: 20 })
    expect(s.light()).toBe(0)
    s.out.go()
    s.run(0.1)
    expect(s.light()).toBeGreaterThan(0)
    s.run(4)
    expect(s.light()).toBe(0)
    expect(s.out.going).toBe(false)
  })
  it('comes down on the ground of the scene and stays there', () => {
    const land = { heightAt: () => 3, size: 40, dug: 0 } as unknown as LabSceneShares['land']
    const s = scene({ height: 10, at: [0, 3, 0] }, { land })
    s.out.go()
    s.run(12)
    expect(s.places().length).toBeGreaterThan(50)
    for (const p of s.places()) expect(p.y).toBeCloseTo(3, 0)
  })
  it('leaves nothing on water', () => {
    const s = scene({ height: 10 }, { sea: () => ({ top: 0.5, depth: 5, land: -4.5, runX: 0, runZ: 0, flood: false }) })
    s.out.go()
    s.run(12)
    expect(s.places()).toHaveLength(0)
  })
  it('gets out of a deep hole it begins in', () => {
    const s = scene({ height: 10, at: [0, 0, 0], ground: (x, z) => Math.min(8, Math.hypot(x, z) * 6) })
    s.out.go()
    expect(s.highest(4)).toBeGreaterThan(12)
  })
  it('goes off by itself with uneven pauses, the first soon', () => {
    const s = scene({ every: 4 })
    const begins: number[] = []
    let [was, t] = [false, 0]
    s.run(60, () => { t += 1 / 60; if (s.out.going && !was) begins.push(t); was = s.out.going })
    expect(begins[0]).toBeLessThan(1.5)
    expect(begins.length).toBeGreaterThan(8)
    expect(begins.length).toBeLessThan(25)
    const gaps = begins.slice(1).map((b, i) => b - begins[i]!)
    expect(Math.max(...gaps)).toBeGreaterThan(Math.min(...gaps) * 1.5)
  })
  it('starts again empty, with what the page asked for before the opening', () => {
    const s = scene({ height: 10 })
    s.out.go()
    s.run(1)
    const before = s.places().length
    expect(before).toBeGreaterThan(20)
    s.out.go()
    s.run(3)
    s.restart()
    expect(s.places()).toHaveLength(0)
    s.run(1)
    expect(s.places().length).toBeGreaterThan(before * 0.5)
    s.run(6)
    expect(s.out.going).toBe(false)
  })
  it('keeps the height each one was asked for with, also before the opening', () => {
    const s = scene({ height: 20 })
    s.out.go()
    s.out.height = 4
    s.out.go(1, [200, 0, 0])
    let [near, far] = [0, 0]
    s.run(2, () => { for (const p of s.places()) if (p.x < 100) near = Math.max(near, p.y); else far = Math.max(far, p.y) })
    expect(near).toBeGreaterThan(far * 2)
  })
  it('goes the way it is sent', () => {
    const s = scene({ height: 10, spread: 0.1, direction: [1, 0, 0], at: [0, 5, 0] })
    s.out.go()
    s.run(0.3)
    expect(s.places().length).toBeGreaterThan(10)
    // Those that have left its mouth.
    const gone = s.places().filter((p) => p.x > 1)
    expect(gone.length).toBeGreaterThan(10)
    for (const p of gone) expect(p.x).toBeGreaterThan(Math.abs(p.z))
    expect(Math.min(...s.places().map((p) => p.x))).toBeGreaterThanOrEqual(-0.01)
  })
  it('takes nonsense for what is usual', () => {
    const s = scene({ height: NaN, width: -1, kind: 'jam' as never, at: [0, NaN, 0], every: NaN })
    s.out.go(NaN, [NaN, 0, 0])
    s.run(2)
    expect(s.places().length).toBeGreaterThan(0)
    for (const p of s.places()) expect(Number.isFinite(p.x + p.y + p.z)).toBe(true)
  })
})

describe('what a burst throws, and what the page has built', () => {
  it('lies on a roof and on the ground, and goes through no wall', () => {
    const s = scene({ height: 20, at: [0, 0, 0] })
    const house = new Mesh(new BoxGeometry(8, 4, 60), new MeshStandardMaterial())
    house.position.set(9, 2, 0)
    s.scene.add(house)
    s.out.go()
    const inside = (p: Vector3) => Math.abs(p.x - 9) < 3.7 && Math.abs(p.z) < 29.7 && p.y < 3.7
    s.run(6, () => { expect(s.places().filter(inside)).toEqual([]) })
    const on = s.places().filter((p) => Math.abs(p.x - 9) < 3.7 && Math.abs(p.z) < 29.7)
    expect(on.length).toBeGreaterThan(10)
    for (const p of on) expect(p.y).toBeGreaterThan(3.9)
  })
})
