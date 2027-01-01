import { Scene, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { wildfireOf } from '../../../lab/land/wildfire'
import type { LabSceneShares, LabStage, LabStep } from '../../../types/lab'

/** A square of 200 metres of forest, a tree every 4. */
function forest(more: Partial<Parameters<typeof wildfireOf>[1]> = {}) {
  const steps: LabStep[] = []
  const stage = { scene: new Scene(), onFrame: (s: LabStep) => { steps.push(s) } } as unknown as LabStage
  const scorch = vi.fn()
  let burnt: (x: number, z: number) => boolean = () => false
  const fire = wildfireOf(stage, {
    size: 200, level: null, treeHeight: 8, bare: false, heightAt: () => 0, scorch, char: (b) => { burnt = b },
    eachTree: (to) => { for (let x = -98; x < 100; x += 4) for (let z = -98; z < 100; z += 4) to(x, z) }, ...more,
  })
  const run = (seconds: number) => { for (let t = 0; t < seconds; t += 0.2) for (const s of steps) s(0.2, t) }
  const step: LabStep = (dt, time) => { for (const s of steps) s(dt, time) }
  return { fire, run, step, scorch, burnt: (x: number, z: number) => burnt(x, z), shares: stage.scene.userData as LabSceneShares }
}

describe('a fire on the land', () => {
  it('goes on from tree to tree until the whole wood has burnt, and is then out', () => {
    const f = forest()
    f.fire.ignite(0, 0)
    f.run(20)
    expect(f.fire.burning).toBeGreaterThan(10)
    f.run(250)
    expect(f.fire.burning).toBe(0)
    expect([f.burnt(0, 0), f.burnt(95, 95), f.burnt(-95, -95)]).toEqual([true, true, true])
    expect(f.scorch.mock.calls.length).toBeGreaterThan(100)
  })
  it('runs faster with the wind than against it', () => {
    const f = forest()
    f.shares.wind = new Vector3(8, 0, 0)
    f.fire.ignite(0, 0)
    f.run(30)
    expect(f.burnt(40, 0)).toBe(true)
    expect(f.burnt(-40, 0)).toBe(false)
  })
  it('gives off its flames and smoke evenly, and never more than there is room for, or the oldest would go out before their time', () => {
    const born: Record<string, { at: number; life: number }[]> = { fire: [], smoke: [] }
    let now = 0
    const particles = (_stage: unknown, { kind, max }: { kind: string; max: number }) => {
      rooms[kind] = max
      return { emit: ({ count = 1, life }: { count?: number; life: number }) => { for (let i = 0; i < count; i++) born[kind]!.push({ at: now, life }) }, clear() {} }
    }
    const rooms: Record<string, number> = {}
    vi.stubGlobal('fx', { particles })
    const f = forest()
    f.fire.ignite(0, 0)
    let most = 0
    for (; now < 60; now += 1 / 60) {
      f.step(1 / 60, now)
      most = Math.max(most, f.fire.burning)
    }
    vi.unstubAllGlobals()
    // More burns at once than there is room to draw at the full rate.
    expect(most).toBeGreaterThan(100)
    for (const [kind, all] of Object.entries(born)) {
      for (let t = 1; t < 60; t++) expect(all.filter((p) => p.at <= t && p.at + p.life > t).length).toBeLessThanOrEqual(rooms[kind]!)
      // In no fifth of a second does one picture have most of what comes out in it.
      const born = new Array<number>(3601).fill(0)
      for (const p of all) born[Math.round(p.at * 60)]!++
      for (let k = 0; k + 12 <= born.length; k += 12) {
        const pictures = born.slice(k, k + 12)
        expect(Math.max(...pictures)).toBeLessThanOrEqual(0.4 * pictures.reduce((a, b) => a + b, 0) + 3)
      }
    }
  })
  it('flames at its front and dies down behind it', () => {
    const flames: { far: number; size: number }[] = []
    let late = false
    const particles = (_stage: unknown, { kind }: { kind: string }) => ({ emit: ({ position, size }: { position: Vector3; size: number }) => { if (late && kind === 'fire') flames.push({ far: Math.hypot(position.x, position.z), size }) }, clear() {} })
    vi.stubGlobal('fx', { particles })
    const f = forest()
    f.fire.ignite(0, 0)
    f.run(8.5)
    late = true
    f.run(1)
    vi.unstubAllGlobals()
    const reach = Math.max(...flames.map((p) => p.far))
    const [front, heart] = [flames.filter((p) => p.far > reach * 0.6), flames.filter((p) => p.far < reach * 0.25)]
    const mean = (all: typeof flames) => all.reduce((sum, p) => sum + p.size, 0) / all.length
    expect(front.length).toBeGreaterThan(10 * heart.length)
    expect(mean(front)).toBeGreaterThan(heart.length ? 1.5 * mean(heart) : 0)
  })
  it('runs faster through grass than through a wood, and is over sooner there', () => {
    const far = (f: ReturnType<typeof forest>) => { let to = 0; for (let x = 0; x < 100; x += 2) if (f.burnt(x, 0)) to = x; return to }
    const [wood, grass] = [forest(), forest({ eachTree: () => {} })]
    for (const f of [wood, grass]) { f.fire.ignite(0, 0); f.run(20) }
    expect(far(grass)).toBeGreaterThan(far(wood))
    grass.run(60)
    expect(grass.fire.burning).toBe(0)
  })
  it('is put out by rain', () => {
    const f = forest()
    f.fire.ignite(0, 0)
    f.run(15)
    f.shares.rain = 1
    f.run(8)
    expect(f.fire.burning).toBe(0)
    expect(f.burnt(95, 95)).toBe(false)
  })
  it('does not cross water, and does not begin on it or on bare ground without trees', () => {
    const f = forest()
    f.shares.water = (x) => ({ top: 0, depth: Math.abs(x - 30) < 15 ? 1 : 0, land: 0, runX: 0, runZ: 0, flood: false })
    f.fire.ignite(30, 0)
    expect(f.fire.burning).toBe(0)
    f.fire.ignite(0, 0)
    f.run(200)
    expect(f.burnt(80, 0)).toBe(false)
    expect(f.burnt(-80, 0)).toBe(true)
    const bare = forest({ bare: true, eachTree: () => {} })
    bare.fire.ignite(0, 0)
    expect(bare.fire.burning).toBe(0)
  })
  it('does not come back over what a blast has already blackened, and leaves its trees to the blast', () => {
    const f = forest()
    f.fire.spent(0, 0, 40)
    f.fire.ignite(0, 0)
    expect(f.fire.burning).toBe(0)
    f.fire.ignite(46, 0)
    f.run(250)
    expect([f.burnt(95, 95), f.burnt(0, 0), f.burnt(20, 0)]).toEqual([true, false, false])
    f.fire.reset()
    f.fire.ignite(0, 0)
    expect(f.fire.burning).toBe(1)
  })
  it('is gone with Start again', () => {
    const f = forest()
    f.fire.ignite(0, 0)
    f.run(5)
    f.fire.reset()
    expect(f.fire.burning).toBe(0)
  })
})
