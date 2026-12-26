import { Box3, Color, Fog, Group, type Object3D, PerspectiveCamera, Scene, Vector3, type WebGLRenderer } from 'three'
import { beforeAll, describe, expect, it } from 'vitest'
import { invent } from '../../lab/city/invent'
import { flatOf, shapeOf, solidsOf } from '../../lab/city/shapes'
import type { LabStep } from '../../types/lab'
import type { CityPart, CityPlan, CityStyle } from '../../types/labCity'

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

  it('has a pitched roof that covers its house and no more', () => {
    expect(roofOf(shapeOf(solidsOf([part([box(0, 0, 14, 8)], { pitched: true, height: 7 })])))).toBeCloseTo(14 * 8, 3)
  })

  it('takes what begins above the street for a part of the building under it', () => {
    const solids = solidsOf([part([box(2, 2, 6)], { base: 10, height: 80 }), part([box(0, 0, 10)], { height: 10 }), part([box(50, 0, 10)])])
    expect(solids.map((s) => [s.parts.length, s.height])).toEqual([[2, 80], [1, 20]])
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
    const city = fx.city(stage, more)
    return { city, stage, run: (seconds: number) => { for (let t = 0; t < seconds; t += 0.05) for (const s of steps) s(0.05, t) } }
  }
  const small: CityPlan = { half: 750, parts: [part([box(0, 0, 20)], { height: 40 }), part([box(300, 0, 20)], { height: 40 }), part([box(900, 0, 20)])], roads: [{ width: 10, line: [-400, 50, 400, 50] }], water: [], green: [] }

  it('is the real place only when one is named and the page found it', () => {
    expect(made(small, { place: 'Oslo' }).city.real).toBe(true)
    expect(made(small).city.real).toBe(false)
    expect(made(undefined, { place: 'Oslo' }).city.real).toBe(false)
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
})
