import RAPIER from '@dimforge/rapier3d-compat'
import { Box3, BoxGeometry, Color, Euler, Fog, Group, type InstancedMesh, Matrix4, Mesh, type Object3D, PerspectiveCamera, Quaternion, Scene, Vector3, type WebGLRenderer } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { invent } from '../../lab/city/invent'
import { areasOf, farOf, flatOf, KIND, shapeOf, solidsOf } from '../../lab/city/shapes'
import { land } from '../../lab/land/land'
import { worldOf } from '../../lab/physics/world'
import type { LabStage, LabStep, LabWaterFelt } from '../../types/lab'
import type { CityPart, CityPlan, CityStyle } from '../../types/lab/city'

// A computer that runs all tests at once and counts what they cover takes several times as long.
vi.setConfig({ testTimeout: 30_000 })

const options = { park: 0.07, river: false, seed: 7 }
const box = (x: number, z: number, w: number, d = w) => [x, z, x + w, z, x + w, z + d, x, z + d]
const part = (rings: number[][], more: Partial<CityPart> = {}): CityPart => ({ rings, base: 0, height: 20, color: -1, ...more })
const at = (g: ReturnType<typeof shapeOf>, name: string, i: number) => { const a = g.attributes[name]!; return [a.getX(i), a.getY(i), a.getZ(i)] as const }

/** The sum of the areas of the triangles that face up, seen from above, and that no triangle's order disagrees with its normal. */
function roofOf(g: ReturnType<typeof shapeOf>) {
  let sum = 0
  const index = g.index!
  for (let i = 0; i < index.count; i += 3) {
    const [a, b, c] = [0, 1, 2].map((k) => at(g, 'position', index.getX(i + k)))
    const up = ((b![2] - a![2]) * (c![0] - a![0]) - (b![0] - a![0]) * (c![2] - a![2])) / 2
    const [e, f] = [[0, 1, 2].map((k) => b![k]! - a![k]!), [0, 1, 2].map((k) => c![k]! - a![k]!)]
    const n = [e[1]! * f[2]! - e[2]! * f[1]!, e[2]! * f[0]! - e[0]! * f[2]!, e[0]! * f[1]! - e[1]! * f[0]!]
    const said = at(g, 'normal', index.getX(i))
    expect(n[0]! * said[0] + n[1]! * said[1] + n[2]! * said[2]).toBeGreaterThan(-1e-6)
    sum += Math.max(0, up)
  }
  return sum
}

describe('the shapes of a city', () => {
  it.each([[false], [true]])('has a roof as large as the outline less its holes, whichever way it is drawn (%s)', (turned) => {
    const ring = (r: number[]) => (turned ? Array.from({ length: r.length / 2 }, (_v, i) => r.slice(r.length - 2 * i - 2, r.length - 2 * i)).flat() : r)
    const g = shapeOf(solidsOf([part([ring(box(0, 0, 10)), ring(box(2, 2, 2)), ring(box(6, 5, 3))], { height: 9 })]))
    expect(roofOf(g)).toBeCloseTo(100 - 4 - 9, 3)
  })

  it('has walls that face out, and in towards a yard', () => {
    const g = shapeOf(solidsOf([part([box(-5, -5, 10), box(-2, -2, 4)])]))
    for (let i = 0; i < g.attributes.position!.count; i++) {
      const [n, p] = [at(g, 'normal', i), at(g, 'position', i)]
      if (n[1]) continue
      const outside = Math.max(Math.abs(p[0]), Math.abs(p[2])) > 4
      expect(Math.sign(n[0] * p[0] + n[2] * p[2])).toBe(outside ? 1 : -1)
    }
  })

  /** What a wheel is made of: two pieces of a few metres on one foot, one near the street and one high over it, with nothing between. */
  const wheel = () => solidsOf([part([box(0, 0, 6)], { base: 1, height: 9 }), part([box(1, 1, 4)], { base: 100, height: 108 })])
  const faces = (g: ReturnType<typeof shapeOf>) => Array.from({ length: g.index!.count / 3 }, (_v, i) => {
    const corners = [0, 1, 2].map((k) => g.index!.getX(i * 3 + k))
    return { n: at(g, 'normal', corners[0]!), y: corners.map((c) => at(g, 'position', c)[1]), kind: g.attributes.look!.getY(corners[0]!) }
  })

  it('closes what floats from below, and paints no windows on the small pieces of it', () => {
    const all = faces(shapeOf(wheel(), undefined, true))
    for (const base of [1, 100]) expect(all.some((f) => f.n[1] < -0.9 && f.y.every((y) => Math.abs(y - base) < 1e-3))).toBe(true)
    expect(all.filter((f) => f.kind === KIND.wall)).toEqual([])
    // A storey that stands on the one under it is a wall as any other, and needs no underside.
    const house = faces(shapeOf(solidsOf([part([box(0, 0, 20)], { height: 9 }), part([box(2, 2, 14)], { base: 9, height: 15 })]), undefined, true))
    expect(house.filter((f) => f.n[1] < -0.9)).toEqual([])
    expect(house.some((f) => f.kind === KIND.wall && f.y.some((y) => y > 9))).toBe(true)
  })

  it('paints no windows on a rim whose pieces rest on each other and never reach the ground', () => {
    const rim = solidsOf([part([box(0, 0, 6)], { base: 40, height: 48 }), part([box(1, 1, 4)], { base: 48, height: 56 })])
    expect(rim).toHaveLength(1)
    expect(faces(shapeOf(rim, undefined, true)).filter((f) => f.kind === KIND.wall)).toEqual([])
  })

  it('keeps the air under what floats when it is seen from far off', () => {
    const far = farOf(wheel()[0]!)
    expect(far.parts.map((p) => [p.base, p.height])).toEqual([[1, 9], [100, 108]])
    const whole = farOf(solidsOf([part([box(0, 0, 20)], { height: 9 }), part([box(2, 2, 14)], { base: 9, height: 15 })])[0]!)
    expect(whole.parts.map((p) => [p.base, p.height])).toEqual([[0, 15]])
  })

  it('has a pitched roof that covers its house and no more', () => {
    expect(roofOf(shapeOf(solidsOf([part([box(0, 0, 14, 8)], { pitched: true, height: 7 })])))).toBeCloseTo(14 * 8, 3)
  })

  it('takes what begins above the street for a part of the building under it', () => {
    const solids = solidsOf([part([box(2, 2, 6)], { base: 10, height: 80 }), part([box(0, 0, 10)], { height: 10 }), part([box(50, 0, 10)])])
    expect(solids.map((s) => [s.parts.length, s.height])).toEqual([[2, 80], [1, 20]])
  })

  it('knows what lies in its water, and that an island in it does not', () => {
    const wet = areasOf([[box(0, 0, 10), box(4, 4, 2)], [box(100, 0, 5)]])
    expect([wet(1, 1), wet(5, 5), wet(102, 2), wet(50, 2)]).toEqual([true, false, true, false])
  })

  it('lays water flat with its islands left out', () => {
    expect(roofOf(flatOf([[box(0, 0, 10), [2, 2, 2, 4, 4, 4, 4, 2]]], 0))).toBeCloseTo(96, 3)
  })
})

describe('an invented city', () => {
  it.each(['modern', 'old', 'low'] as CityStyle[])('of the style %s is the same for the same seed, whole, and light enough to draw', (style) => {
    const plan = invent({ ...options, style })
    expect(invent({ ...options, style })).toEqual(plan)
    expect(invent({ ...options, style, seed: 8 })).not.toEqual(plan)
    expect(plan.parts.flatMap((p) => p.rings.flat()).every(Number.isFinite)).toBe(true)
    expect(plan.parts.every((p) => p.height > p.base)).toBe(true)
    expect(shapeOf(solidsOf(plan.parts)).index!.count / 3).toBeLessThan(260_000)
  })

  it('is as high as it is told, and has its river free of buildings', () => {
    expect(Math.max(...invent({ ...options, style: 'modern', tallest: 40 }).parts.map((p) => p.height))).toBeLessThanOrEqual(40)
    const plan = invent({ ...options, style: 'old', river: true })
    expect(plan.water).toHaveLength(1)
  })
})

describe('fx.city', () => {
  let fx: { city: (stage: object, options?: object) => any }
  beforeAll(async () => {
    Object.assign(globalThis, { fx: {} })
    await import('../../lab/city')
    fx = (globalThis as unknown as { fx: typeof fx }).fx
  })
  function made(given?: CityPlan, more: object = {}) {
    Object.assign(globalThis, { labCity: given })
    const steps: LabStep[] = []
    const stage = { scene: new Scene(), sun: null, onFrame: (s: LabStep) => steps.push(s) }
    const city = fx.city(stage, { seed: 7, ...more })
    return { city, stage, run: (seconds: number) => { for (let t = 0; t < seconds; t += 0.05) for (const s of steps) s(0.05, t) } }
  }
  const small: CityPlan = { half: 750, parts: [part([box(0, 0, 20)], { height: 40 }), part([box(300, 0, 20)], { height: 40 }), part([box(900, 0, 20)])], roads: [{ width: 10, line: [-400, 50, 400, 50] }], water: [], green: [] }

  it('is the real place only when one is named and the page found it', () => {
    expect(made(small, { place: 'Oslo' }).city.real).toBe(true)
    expect(made(small).city.real).toBe(false)
    expect(made(undefined, { place: 'Oslo' }).city.real).toBe(false)
  })

  const metreOf = (more: object, shares: object = {}) => {
    Object.assign(globalThis, { labCity: undefined })
    const stage = { scene: new Scene(), sun: null, onFrame: () => {} }
    Object.assign(stage.scene.userData, shares)
    const city = fx.city(stage, { seed: 7, ...more })
    return { city, metre: stage.scene.userData.metre as number }
  }

  it('stands on the land of a scene that would bury it, and builds no house where the land climbs away', () => {
    const flat = metreOf({ size: 150, ground: false }).city
    expect(flat.group.position.y).toBe(0)
    // A valley: its floor 7 up, and a wall of it from 30 out to one side.
    const land = { metre: 0.5, heightAt: (_x: number, z: number) => (z < -30 ? 20 : 7) }
    const { city } = metreOf({ size: 150, ground: false }, { land })
    expect(city.group.position.y).toBeCloseTo(7)
    expect(city.buildings.length).toBeGreaterThan(0)
    expect(city.buildings.length).toBeLessThan(flat.buildings.length)
    for (const b of city.buildings) expect(land.heightAt(b.x, b.z)).toBe(7)
    expect(city.heightAt(200, 200)).toBeCloseTo(7)
    // In a hollow it stands on its floor and does not hang over it; over a sea there is nothing to stand on.
    expect(metreOf({ size: 150, ground: false }, { land: { metre: 0.5, heightAt: () => -3 } }).city.group.position.y).toBe(-3)
    expect(metreOf({ size: 150, ground: false }, { land: { metre: 0.5, level: 0, heightAt: () => -3 } }).city.group.position.y).toBe(0)
  })

  it('levels the hills of a land under it, and builds neither houses nor streets in the sea or on a mountain', () => {
    const scene = new Scene()
    const stage = { scene, sun: null, camera: undefined, controls: { target: new Vector3() }, onFrame: () => {} } as unknown as LabStage
    // Hills under the city, the sea to the left of it and a mountain in one corner.
    const height = (x: number, z: number) => (x < -40 ? -8 : 4 + 2 * Math.sin(x / 9) * Math.cos(z / 7) + (x > 45 && z > 45 ? 60 : 0))
    land(stage, () => {}, { size: 400, height, level: 0, seed: 3, around: 'sea' })
    const { heightAt } = scene.userData.land as { heightAt(x: number, z: number): number }
    const far = heightAt(150, -20)
    const city = fx.city(stage, { seed: 7, size: 150, ground: false })
    const [up, off] = [city.group.position.y, { house: 0, street: 0 }]
    expect(up).toBeGreaterThan(2)
    for (const b of city.buildings) off.house = Math.max(off.house, Math.abs(heightAt(b.x, b.z) - up))
    for (const r of city.roads) for (const [x, z] of r.points) off.street = Math.max(off.street, Math.abs(heightAt(x, z) - up))
    expect(city.buildings.length).toBeGreaterThan(200)
    expect(city.roads.length).toBeGreaterThan(5)
    expect(off.house).toBeLessThanOrEqual(city.metre)
    expect(off.street).toBeLessThanOrEqual(city.metre)
    expect(heightAt(-60, 0)).toBeLessThan(0)
    expect(heightAt(60, 60)).toBeGreaterThan(40)
    expect(heightAt(150, -20)).toBeCloseTo(far)
    // The land was made before the city and could only guess how large a tree is beside its houses.
    const camera = new PerspectiveCamera()
    Object.assign(stage, { camera })
    expect(scene.userData.land.metre).toBeCloseTo(1)
    scene.updateMatrixWorld()
    scene.onBeforeRender({} as never, scene, camera, null as never, null as never, null as never)
    expect(scene.userData.land.metre).toBeCloseTo(city.metre)
  })

  it('spares the houses a hill of its land hides from a blast, unless it went off high over them', () => {
    const land = { metre: 0.5, heightAt: (x: number) => (x > 20 && x < 30 ? 30 : 0) }
    const harmed = (up: number) => {
      const { city } = metreOf({ size: 150, ground: false }, { land })
      return city.hit(0, 0, 60, Object.assign((far: number) => (far > 60 ? 0 : 1), { up }))
    }
    const low = harmed(0)
    expect(low.some((b: { x: number }) => b.x < -30)).toBe(true)
    expect(low.some((b: { x: number }) => b.x > 35)).toBe(false)
    expect(harmed(400).some((b: { x: number }) => b.x > 35)).toBe(true)
  })

  it('goes on sparing a house behind a hill as the front of the same blast runs far past it', () => {
    const land = { metre: 0.5, heightAt: (x: number) => (x > 20 && x < 30 ? 30 : 0) }
    const { city } = metreOf({ size: 150, ground: false }, { land })
    // Hard enough to wreck out to 60, and only windows beyond: told of again and again as it goes out.
    const front = () => Object.assign((far: number) => (far < 60 ? 1 : 0.1), { near: 60 })
    const harmed = [60, 120, 400].flatMap((radius) => city.hit(0, 0, radius, front()) as { x: number; harm: number }[])
    expect(harmed.some((b) => b.x < -30)).toBe(true)
    expect(harmed.some((b) => b.x > 35 && b.x < 60 && b.harm > 0.5)).toBe(false)
  })

  it('spares nothing behind a hill that the growing front of a great blast is soon close enough to go over', () => {
    const land = { metre: 0.5, heightAt: (x: number) => (x > 20 && x < 30 ? 30 : 0) }
    const { city } = metreOf({ size: 150, ground: false }, { land })
    const front = (near: number) => Object.assign((far: number) => (far <= near ? 1 : 0.1), { id: 1, near })
    city.hit(0, 0, 40, front(20))
    const harmed = city.hit(0, 0, 200, front(200)) as { x: number }[]
    expect(harmed.some((b) => b.x > 35 && b.x < 60)).toBe(true)
  })

  it('writes nothing on the force a page gives it, which the page may use again elsewhere', () => {
    const land = { metre: 0.5, heightAt: () => 0 }
    const { city } = metreOf({ size: 150, ground: false }, { land })
    const force = (far: number) => (far > 40 ? 0 : 1)
    city.hit(0, 0, 40, force)
    expect(Object.keys(force)).toEqual([])
  })

  it('is a kilometre and a half wide of its own accord, and as wide as it is told', () => {
    expect(metreOf({ size: 150 }).metre).toBeCloseTo(0.1)
    expect(metreOf({ size: 150, width: 300 }).metre).toBeCloseTo(0.5)
    expect(metreOf({ size: 20, width: 40 }).metre).toBeCloseTo(20 / 200)
  })

  it('that is made up takes the scale the scene already has, and keeps to its widths', () => {
    expect(metreOf({ size: 20 }, { metre: 0.045 }).metre).toBeCloseTo(0.045)
    expect(metreOf({ size: 20 }, { land: { scaled: 0.045 } }).metre).toBeCloseTo(0.045)
    expect(metreOf({ size: 20 }, { land: { metre: 0.045 } }).metre).toBeCloseTo(20 / 1500)
    expect(metreOf({ size: 150 }, { metre: 1 }).metre).toBeCloseTo(150 / 200)
    expect(metreOf({ size: 150 }, { metre: 0.01 }).metre).toBeCloseTo(150 / 4000)
    // Five cities are built here: close to the usual limit on a shared runner.
  }, 20_000)

  it('that is small has its river and its houses inside it', () => {
    const plan = invent({ ...options, style: 'old', river: true, width: 300 })
    expect(plan.half).toBe(150)
    expect(plan.water).toHaveLength(1)
    const near = plan.parts.filter((p) => Math.abs(p.rings[0]![0]!) < 150 && Math.abs(p.rings[0]![1]!) < 150)
    expect(near.length).toBeGreaterThan(20)
  })

  it('gives its buildings and streets in the units of the scene', () => {
    const { city, stage } = made(small, { place: 'Oslo', size: 150 })
    expect(city.metre).toBeCloseTo(0.1)
    expect(city.buildings).toHaveLength(2)
    expect(city.buildings[0]).toMatchObject({ x: 1, z: 1, width: 2, depth: 2, height: 4, harm: 0 })
    expect(city.roads[0].points[0]).toEqual([-40, 5])
    expect(city.heightAt(1, 1)).toBeCloseTo(4)
    expect(city.heightAt(10, 10)).toBe(0)
    expect(city.street().from[1]).toBe(0)
    expect(stage.scene.children[0]).toBeInstanceOf(Group)
  })

  it('brings down what is hit hard, less the farther off, and puts it all back', () => {
    const { city, run } = made(small, { place: 'Oslo' })
    const [near, far] = city.buildings
    expect(city.hit(0, 0, 5)).toEqual([near])
    expect(city.hit(0, 0, 5)).toEqual([])
    run(6)
    expect(near.stands).toBeLessThan(near.height * 0.1)
    expect(city.heightAt(1, 1)).toBeLessThan(0.5)
    expect(city.hit(0, 0, 60)).toEqual([far])
    expect(far.harm).toBeLessThan(near.harm)
    city.reset()
    run(1)
    expect([near.stands, near.harm, far.harm]).toEqual([near.height, 0, 0])
  })

  it('scorches the land beyond for a blast wider than itself, also with no house left to harm', () => {
    const burn = vi.fn()
    Object.assign(fx, { land: { of: () => ({ mesh: new Group(), heightAt: () => 0, burn, reset: () => {} }) } })
    const { city } = made(small, { place: 'Oslo', size: 150 })
    city.hit(0, 0, 500)
    burn.mockClear()
    city.hit(0, 0, 400)
    expect(burn).toHaveBeenCalledWith(0, 0, 4000, 1, expect.any(Function))
    // Another of the same size elsewhere scorches its own place, and is not taken for the first one's front.
    const bomb = () => Object.assign((far: number) => (far > 400 ? 0 : 1), {})
    city.hit(0, 0, 400, bomb())
    burn.mockClear()
    city.hit(30, 0, 400, bomb())
    expect(burn).toHaveBeenCalledOnce()
    Object.assign(fx, { land: undefined })
  })

  it('keeps to its square where the scene has a ground of its own', () => {
    expect(made(small, { place: 'Oslo', ground: false }).city.buildings).toHaveLength(2)
    const { city } = made(undefined, { ground: false, size: 100, style: 'old' })
    for (const { points } of city.roads) for (const [x, z] of points) expect(Math.max(Math.abs(x), Math.abs(z))).toBeLessThanOrEqual(50)
    expect(city.heightAt(60, 0)).toBe(0)
  })

  it('changes one building by hand, and bears options that make no sense', () => {
    const { city } = made(small, { place: 'Oslo' })
    city.change(city.buildings[0], { height: 1, harm: 5, color: '#ff0000' })
    expect(city.buildings[0]).toMatchObject({ stands: 1, harm: 1 })
    city.change(undefined, { height: 1 })
    city.sway('x', NaN)
    city.night = 3
    expect(city.night).toBe(1)
    expect(() => made(undefined, { style: 'gothic', size: -3, tallest: 'high', park: NaN, traffic: 9 })).not.toThrow()
  })

  /** How much of what stands `beyond` the middle, seen from `away`, the air takes: 0 is clear and 1 is gone. */
  function hidden(stage: { scene: Scene }, away: number, beyond: number) {
    const camera = new PerspectiveCamera()
    camera.position.set(0, away * 0.6, away * 0.8)
    camera.updateMatrixWorld()
    stage.scene.onBeforeRender(null as unknown as WebGLRenderer, stage.scene, camera, null as never, null as never, null as never)
    const fog = stage.scene.fog as Fog
    return Math.max(0, Math.min(1, (away + beyond - fog.near) / (fog.far - fog.near)))
  }

  it('is seen clearly to its last house from anywhere, and only what lies far behind it fades', () => {
    const { stage } = made(undefined, { size: 300 })
    for (const away of [5, 300, 1266, 4000]) {
      expect(hidden(stage, away, 0.875 * 300)).toBe(0)
      expect(hidden(stage, away, 300 * 5)).toBe(1)
    }
  })

  it('has as much haze as is asked for, and its middle is still seen through the thickest from afar', () => {
    const middle = (haze: number) => hidden(made(undefined, { size: 300, haze }).stage, 1266, 0)
    expect(middle(0.3)).toBe(0)
    expect(middle(1)).toBeGreaterThan(0.2)
    expect(middle(1)).toBeLessThan(0.5)
    expect(made(undefined, { haze: 0 }).stage.scene.fog).toBeNull()
  })

  it('fades into the very colour of the sky, so that both change together', () => {
    const horizon = new Color('#bcd6e8')
    const scene = new Scene()
    scene.userData.air = { top: new Color(), horizon }
    fx.city({ scene, sun: null, onFrame: () => {} })
    horizon.set('#102030')
    expect((scene.fog as Fog).color.getHexString()).toBe('102030')
  })

  it('leaves the air alone when the page sets its own', () => {
    const { stage } = made(undefined, { size: 300 })
    const own = new Fog('#ffffff', 1, 2)
    stage.scene.fog = own
    const camera = new PerspectiveCamera()
    stage.scene.onBeforeRender(null as unknown as WebGLRenderer, stage.scene, camera, null as never, null as never, null as never)
    expect([own.near, own.far]).toEqual([1, 2])
  })

  it('is what the camera is stood for, with room above it for what rises', () => {
    const { city, stage } = made(undefined, { size: 300 })
    const seen: Vector3[] = []
    const from: (Vector3 | undefined)[] = []
    const camera = new PerspectiveCamera(45, 1000 / 560)
    Object.assign(stage, { camera, fit: (o: Object3D, side?: Vector3) => { from.push(side); seen.push(new Box3().setFromObject(o).getSize(new Vector3())) } })
    city.view()
    city.view(120)
    city.view('high')
    expect(seen.map((v) => [Math.round(v.x), Math.round(v.z)])).toEqual([[300, 300], [300, 300], [300, 300]])
    expect(seen[1]!.y).toBeCloseTo(120)
    expect(seen[0]!.y).toBeLessThan(60)
    expect(seen[2]!.y).toBe(seen[0]!.y)
    // On a phone it looks down from higher up.
    camera.aspect = 390 / 560
    city.view()
    expect(from.slice(0, 3)).toEqual([undefined, undefined, undefined])
    expect(from[3]!.y).toBeGreaterThan(0.8)
  })

  describe('with water about (fx.water)', () => {
    // One street of 800 metres, in units of 10 metres; a car on it stands 0.2 metres up, a quarter of the street's width off its middle.
    const street: CityPlan = { ...small, parts: [part([box(-400, 60, 800, 20)], { height: 40 })] }
    const still = { depth: 0, land: 0, runX: 0, runZ: 0, flood: false }
    /** Water whose surface is so many metres above the street, running at so many metres a second. */
    const flood = (deep: number, runX = 0, runZ = 0): LabWaterFelt => ({ top: deep / 10, depth: deep / 10, land: 0, runX: runX / 10, runZ: runZ / 10, flood: true })
    function town(given = street) {
      const all = made(given, { place: 'Oslo', size: 150, traffic: 1 })
      const water: { at: (x: number, z: number) => LabWaterFelt | null } = { at: () => ({ ...still, top: -0.3 }) }
      all.stage.scene.userData.water = (x: number, z: number) => water.at(x, z)
      const body = all.city.group.children.find((c: Object3D) => (c as InstancedMesh).isInstancedMesh) as InstancedMesh
      /** Where each car is, in metres, and how far it leans. */
      const cars = () => Array.from({ length: body.count }, (_c, i) => {
        const [m, p, q] = [new Matrix4(), new Vector3(), new Quaternion()]
        body.getMatrixAt(i, m)
        m.decompose(p, q, new Vector3())
        const e = new Euler().setFromQuaternion(q, 'YXZ')
        const paint = new Color()
        body.getColorAt(i, paint)
        return { x: p.x, y: p.y, z: p.z, lean: Math.hypot(e.x, e.z), paint: paint.getHexString() }
      })
      return { ...all, water, cars }
    }
    const moved = (a: { x: number; z: number }[], b: { x: number; z: number }[]) => a.filter((c, i) => Math.hypot(b[i]!.x - c.x, b[i]!.z - c.z) > 0.01).length

    it('has cars that drive while the sea lies below the street, and beyond the water', () => {
      const { cars, run, water } = town()
      const before = cars()
      expect(before.length).toBeGreaterThan(10)
      run(1)
      expect(moved(before, cars())).toBe(before.length)
      water.at = () => null
      const then = cars()
      run(1)
      expect(moved(then, cars())).toBe(before.length)
      expect(cars().every((c) => Math.abs(c.y - 0.2) < 1e-4)).toBe(true)
    })

    it('has cars that stall in shallow water, and do not drive on when it is gone', () => {
      const { cars, run, water } = town()
      water.at = () => flood(0.65)
      run(0.1)
      const stood = cars()
      run(2)
      water.at = () => ({ ...still, top: 0 })
      run(2)
      expect(moved(stood, cars())).toBe(0)
      expect(cars().every((c) => Math.abs(c.y - 0.2) < 1e-4)).toBe(true)
    })

    it('has cars that float in deep water, go where it runs, and are left where it leaves them', () => {
      const { cars, run, water, city } = town()
      const before = cars()
      water.at = () => flood(5, 4)
      run(5)
      const swept = cars()
      expect(swept.every((c) => c.y > 4 && c.y < 5)).toBe(true)
      expect(swept.every((c, i) => c.x - before[i]!.x > 10)).toBe(true)
      expect(swept.some((c) => c.lean > 0.05)).toBe(true)
      water.at = () => ({ ...still, top: 0 })
      run(3)
      const left = cars()
      expect(left.every((c) => Math.abs(c.y - 0.2) < 0.05)).toBe(true)
      run(2)
      expect(moved(left, cars())).toBe(0)
      city.reset()
      expect(cars()).toEqual(before)
    })

    it('has cars that a house in the way holds up, and that go over it once it is down', () => {
      const { cars, run, water, city } = town()
      water.at = () => flood(3, 0, 5)
      run(6)
      expect(cars().every((c) => c.z < 60.01)).toBe(true)
      city.change(city.buildings[0], { height: 0 })
      run(4)
      expect(cars().some((c) => c.z > 65)).toBe(true)
    })

    it('has no car burnt by a hit of the flood, and none that stays on the ground for it', () => {
      const { cars, run, water, city } = town()
      const paints = cars().map((c) => c.paint)
      water.at = () => flood(5)
      city.hit(0, 7, 60, 0.9)
      run(3)
      expect(cars().map((c) => c.paint)).toEqual(paints)
      expect(cars().every((c) => c.y > 4)).toBe(true)
    })

    it('has no land beyond scorched by a hit of the flood', () => {
      const burn = vi.fn()
      Object.assign(fx, { land: { of: () => ({ mesh: new Group(), heightAt: () => 0, burn, reset: () => {} }) } })
      const { city, water } = town()
      water.at = () => flood(5)
      city.hit(0, 0, 500)
      expect(burn).not.toHaveBeenCalled()
      Object.assign(fx, { land: undefined })
    })

    it('has one house washed by itself, as by a hit that it alone stands in', () => {
      const { city, stage } = made(small, { place: 'Oslo', size: 150 })
      const [first, second] = city.buildings
      stage.scene.userData.city.wash(1, second.x, second.z, 1)
      expect([first.harm, second.harm > 0.5]).toEqual([0, true])
    })

    it('still burns cars where the blast is over the sea, and lifts those too when the water comes', () => {
      const { cars, run, water, city } = town()
      water.at = () => ({ ...flood(3), top: -0.3, flood: false })
      city.hit(0, 7, 60, 0.9)
      expect(cars().every((c) => c.paint === '171513')).toBe(true)
      water.at = () => flood(5)
      run(3)
      expect(cars().every((c) => c.y > 4)).toBe(true)
    })

    it('says how large a metre is, for the water to know what a thin film of it is', () => {
      expect(town().stage.scene.userData.metre).toBeCloseTo(0.1)
    })
  })

  describe('with a world (fx.world)', () => {
    const engine = RAPIER.init().then(() => RAPIER)
    async function town(given = small) {
      const all = made(given, { place: 'Oslo', size: 150, traffic: 1 })
      const world = worldOf(engine, all.stage as unknown as LabStage)
      await engine
      await null
      const copies = all.city.group.children.filter((c: Object3D) => (c as InstancedMesh).isInstancedMesh) as InstancedMesh[]
      const at = (mesh: InstancedMesh, i = 0) => { const m = new Matrix4(); mesh.getMatrixAt(i, m); return new Vector3().setFromMatrixPosition(m) }
      return { ...all, world, body: copies[0]!, pieces: copies.find((c) => c.count === 400)!, at }
    }

    it('takes the size of a metre from it, and stands things on its streets and roofs', async () => {
      const { world, run, stage } = await town()
      expect(world.metre).toBeCloseTo(0.1)
      const crate = (x: number, z: number) => { const m = new Mesh(new BoxGeometry(0.2, 0.2, 0.2)); m.position.set(x, 6, z); stage.scene.add(m); return world.add(m, { material: 'metal' }) }
      const [street, roof] = [crate(-20, -20), crate(1, 1)]
      run(6)
      expect(street.position.y).toBeCloseTo(0.1, 1)
      expect(roof.position.y).toBeCloseTo(4.1, 1)
    })

    it('has cars that drive on as before, are thrown by a blast, and drive again after a restart', async () => {
      const { world, run, body, at, city } = await town()
      const first = at(body)
      run(0.5)
      expect(at(body).distanceTo(first)).toBeGreaterThan(1)
      const [before, high] = [at(body), body.count]
      expect(high).toBeGreaterThan(3)
      world.blast([before.x / 10, 0, before.z / 10 + 0.3], { reach: 3 })
      run(0.4)
      expect(at(body).y).toBeGreaterThan(0.5)
      run(5)
      const rest = at(body)
      run(0.5)
      expect(at(body).distanceTo(rest)).toBeLessThan(0.05)
      world.reset()
      city.reset()
      expect(at(body).distanceTo(first)).toBeLessThan(0.01)
      run(0.5)
      expect(at(body).distanceTo(first)).toBeGreaterThan(1)
    })

    it('may be put back alone: its cars drive again and its pieces are gone from the world', async () => {
      const { world, run, body, at, city, pieces } = await town()
      const first = at(body)
      run(0.3)
      city.hit(1, 1, 5, 1)
      world.blast([at(body).x / 10, 0, at(body).z / 10 + 0.3], { reach: 3 })
      run(0.2)
      const thrown = at(pieces)
      run(3)
      city.reset()
      expect(at(body).distanceTo(first)).toBeLessThan(0.01)
      run(0.5)
      expect(at(body).distanceTo(first)).toBeGreaterThan(1)
      expect(at(body).y).toBeCloseTo(first.y, 5)
      expect(world.things).toHaveLength(body.count)
      world.reset()
      city.reset()
      run(0.3)
      city.hit(1, 1, 5, 1)
      world.blast([at(body).x / 10, 0, at(body).z / 10 + 0.3], { reach: 3 })
      run(0.2)
      expect(at(pieces).distanceTo(thrown)).toBeLessThan(0.01)
    })

    it('has cars that a flood lifts and carries off', async () => {
      const { run, body, at, stage } = await town()
      let water: LabWaterFelt = { top: -0.1, land: 0, depth: 0, runX: 0, runZ: 0, flood: false }
      stage.scene.userData.water = () => water
      run(0.3)
      water = { top: 0.3, land: 0, depth: 0.3, runX: 0, runZ: 0.4, flood: true }
      const before = at(body)
      run(4)
      expect(at(body).y).toBeGreaterThan(1.5)
      expect(at(body).z - before.z).toBeGreaterThan(4)
    })

    it('has houses that throw pieces as they come down, and let things fall through where they stood', async () => {
      const { world, run, city, pieces, stage } = await town()
      const m = new Mesh(new BoxGeometry(0.2, 0.2, 0.2))
      m.position.set(1, 4.2, 1)
      const crate = world.add(m, { material: 'metal' })
      run(0.5)
      expect(crate.position.y).toBeGreaterThan(4)
      expect(pieces.visible).toBe(false)
      city.hit(1, 1, 5, 1)
      run(8)
      expect(pieces.visible).toBe(true)
      expect(world.things.length).toBeGreaterThan(5)
      expect(crate.position.y).toBeLessThan(1)
      world.reset()
      city.reset()
      expect(pieces.visible).toBe(false)
      expect(stage.scene.userData.city.standing[0].height).toBeCloseTo(4)
    })
  })
})
