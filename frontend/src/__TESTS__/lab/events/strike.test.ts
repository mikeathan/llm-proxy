import { type Mesh, PerspectiveCamera, type PointLight, type Points, Scene, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { strike } from '../../../lab/events/strike'
import { fieldOf } from '../../../lab/field/field'
import type { LabFrameClock, LabSceneShares, LabStage, LabStep } from '../../../types/lab'
import type { LabStrikeOptions } from '../../../types/lab/strike'

vi.mock('../../../lab/looks/noise', () => ({ noisePicture: () => null }))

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
  const city = { hit: vi.fn((..._: unknown[]) => [] as unknown[]), crater: vi.fn(() => true), burn: vi.fn(), ground: { heightAt: () => 0 }, topAt: () => 0 }
  const sky = { change: vi.fn(), reset: vi.fn() }
  Object.assign(stage.scene.userData, { metre: 0.1, city, sky } as unknown as LabSceneShares)
  const clock = { beforeRestart: (run: () => void) => { restarts.push(run) } } as unknown as LabFrameClock
  // Stands for a city in the field: it is told how far the blast has come and is asked for the hole.
  fieldOf(stage, clock).add({ react: (c) => { city.hit(c.x, c.z, c.radius, Object.assign(c.force, { ground: c.ground })) }, dig: city.crater })
  const out = strike(stage, options, clock)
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
  it('goes off on the ground or the water that is there, whatever height the page gave', () => {
    const heightOf = (more: (shares: LabSceneShares) => void) => {
      const s = scene({ kilotons: 1, at: [5, 0, 5] })
      more(s.stage.scene.userData as LabSceneShares)
      s.out.go()
      return (s.stage.scene.children.find((c) => (c as PointLight).isPointLight && c.position.x === 5) as PointLight).position.y
    }
    const flat = heightOf(() => {})
    expect(heightOf((shares) => { shares.city!.ground.heightAt = () => 40 })).toBeCloseTo(flat + 40)
    expect(heightOf((shares) => { shares.water = () => ({ depth: 3, top: 7, land: 4 }) as ReturnType<NonNullable<LabSceneShares['water']>> })).toBeCloseTo(flat + 7)
  })
  it('is no small atom bomb: a ton of explosive has a cloud and a pace of its own size', () => {
    const seconds = (kilotons: number) => {
      const s = scene({ kilotons })
      s.out.go()
      let n = 0
      while (s.out.going && n < 11) { s.run(0.5); n += 0.5 }
      const cap = s.stage.scene.children.find((c) => (c as Points).isPoints) as Points
      s.run(4)
      const [at, heights] = [cap.geometry.attributes.position!, [] as number[]]
      for (let i = 0; i < cap.geometry.drawRange.count; i++) heights.push(at.getY(i) / 0.1)
      return { broken: n, high: Math.max(...heights) }
    }
    const [ton, city] = [seconds(0.001), seconds(15)]
    expect(ton.broken).toBeLessThan(4)
    expect(city.broken).toBeGreaterThanOrEqual(11)
    expect(ton.high).toBeLessThan(250)
    expect(ton.high).toBeGreaterThan(60)
    expect(city.high).toBeGreaterThan(700)
  })
  it('sends the front out without ever speeding up, and does not stop it in sight', () => {
    const s = scene({ kilotons: 15 })
    s.out.go()
    s.run(10.5)
    const radii = (s.city.hit.mock.calls as unknown as number[][]).map((c) => c[2]!)
    const steps = radii.slice(1).map((r, i) => r - radii[i]!).filter((d, i) => radii[i + 1]! < s.out.size.windows * 0.1 - 1e-6 && d > 0)
    expect(steps.length).toBeGreaterThan(20)
    for (let i = 1; i < steps.length; i++) expect(steps[i]!).toBeLessThanOrEqual(steps[i - 1]! * 1.05)
    expect(steps[steps.length - 1]!).toBeGreaterThan(steps[0]! * 0.2)
  })
  it('harms by how far off a house is: flat in the middle, broken windows at the edge, and nothing in one step', () => {
    const s = scene({ kilotons: 15 })
    s.out.go()
    s.run(1)
    const force = (s.city.hit.mock.calls[0] as unknown[])[3] as (d: number) => number
    const at = (metres: number) => force(metres * 0.1)
    const { size } = s.out
    expect(at(0)).toBeGreaterThan(1)
    expect(at(size.blocks)).toBeCloseTo(0.8, 1)
    expect(at(size.flattened)).toBeCloseTo(0.6, 1)
    expect(at(size.windows)).toBeCloseTo(0.2, 1)
    expect(at(size.windows * 2)).toBe(0)
  })
  // Some 44 seconds of the blast are worked through, which on a slow machine that counts coverage takes longer than a test is given.
  it('buries the land only as far as the front that is seen has come, and not past what it flattens', () => {
    const s = scene({ meteor: { diameter: 120 } })
    s.out.go()
    const reached: number[] = []
    s.city.hit.mockImplementation((...given: unknown[]) => { reached.push((given[3] as { ground: number }).ground); return [] })
    s.run(2.6 + 11.5)
    const flat = s.out.size.flattened * 0.1
    expect(reached[reached.length - 1]!).toBeLessThan(flat * 0.8)
    s.run(30)
    expect(reached[reached.length - 1]!).toBeCloseTo(flat, -2)
    expect(Math.max(...reached)).toBeLessThanOrEqual(flat)
  }, 30_000)
  it('starts the view of a meteor near enough to see what it wrecks, with all of its cloud, and farther off on a tall screen', () => {
    const view = (aspect: number) => {
      const s = scene({ meteor: { diameter: 120 } })
      s.camera.aspect = aspect
      s.out.go()
      const eye = s.flights[0]!
      return { off: Math.hypot(eye.x, eye.z) / 0.1, up: eye.y / 0.1 }
    }
    const wide = view(1.6)
    expect(wide.off).toBeGreaterThan(7000)
    expect(wide.off).toBeLessThan(12_500)
    expect(wide.up / wide.off).toBeLessThan(0.6)
    expect(view(0.55).off).toBeGreaterThan(wide.off * 1.2)
  })
  it('draws the camera farther back for every larger one', () => {
    const off = (given: LabStrikeOptions) => { const s = scene(given); s.out.go(); return s.flights[0]!.length() }
    // Bombs and meteors are framed each their own way, a meteor from nearer (below).
    for (const all of [[off({ kilotons: 15 }), off({ kilotons: 475 })], [off({ meteor: { diameter: 100 } }), off({ meteor: { diameter: 500 } }), off({ meteor: { diameter: 1000 } })]]) {
      for (let i = 1; i < all.length; i++) expect(all[i]!).toBeGreaterThan(all[i - 1]! * 1.05)
    }
  })
  it('lets the mushroom cloud break up and drift off, its stem first, so that none of it stands for ever', () => {
    const s = scene({ kilotons: 1000 })
    s.out.go()
    /** The puffs of the cloud that are alive: how many, where their middle is along the wind, and how many stand low by the axis. */
    const cloud = () => {
      const points = s.stage.scene.children.find((o) => (o as Points).isPoints && (o as Points).geometry.getAttribute('position').count === 2900) as Points
      const [at, n] = [points.geometry.getAttribute('position'), points.geometry.drawRange.count]
      let [x, top] = [0, 0]
      for (let i = 0; i < n; i++) { x += at.getX(i) / n; top = Math.max(top, at.getY(i)) }
      let low = 0
      for (let i = 0; i < n; i++) if (at.getY(i) < top * 0.25) low++
      return { n, x, low }
    }
    s.run(20)
    const risen = cloud()
    expect(risen.low).toBeGreaterThan(20)
    s.run(45)
    const later = cloud()
    expect(later.low).toBeLessThan(risen.low * 0.15)
    expect(later.x - risen.x).toBeGreaterThan(s.out.size.fireball * 0.1)
    s.run(50)
    expect(cloud().n).toBeLessThan(risen.n * 0.03)
  }, 60_000)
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
  it('never shakes the view: once it has drawn back the camera stands still as the front passes', () => {
    const s = scene({ kilotons: 1000 })
    s.out.go()
    s.run(2)
    const still = s.camera.position.clone()
    for (let i = 0; i < 300; i++) { s.run(1 / 30); expect(s.camera.position.distanceTo(still)).toBeLessThan(1e-6) }
    expect(s.flights).toHaveLength(1)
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

describe('a bomb that goes off in the air or on the ground', () => {
  it('is as the page says, and else as the real one was', () => {
    const { out } = scene({ kilotons: 100 })
    expect(out.size.airburst).toBe(false)
    expect(out.set({ kilotons: 100, burst: 'air' })).toMatchObject({ airburst: true, crater: 0 })
    // Another size of the same kind, as from a slider.
    expect(out.set({ kilotons: 300 }).airburst).toBe(true)
    expect(out.set({ bomb: 'Ivy Mike, 1952 (10 Mt)' }).airburst).toBe(false)
    expect(out.set({ bomb: 'Hiroshima, 1945 (15 kt)' }).airburst).toBe(true)
    expect(out.set({ bomb: 'Hiroshima, 1945 (15 kt)', burst: 'ground' })).toMatchObject({ airburst: false })
    expect(out.words).toContain('crater')
  })
  it('digs no hole and hides nobody behind a hill where it is high up', () => {
    const s = scene({ kilotons: 100, burst: 'air' })
    s.out.go()
    s.run(1)
    expect(s.city.crater).not.toHaveBeenCalled()
  })
})

describe('the camera of a blast that a button sets off', () => {
  it('is the scene moving the view by itself, though the owner pressed', () => {
    const s = scene({ kilotons: 100 })
    let itself = 0
    ;(s.stage.scene.userData as LabSceneShares).byItself = (run) => { itself++; run() }
    s.out.go()
    expect(itself).toBeGreaterThan(0)
    expect(s.flights).toHaveLength(1)
  })
})
