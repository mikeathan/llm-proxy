import { BoxGeometry, Color, type InstancedMesh, type Material, Mesh, MeshStandardMaterial, PerspectiveCamera, Raycaster, Scene, SphereGeometry, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { pointsOf } from '../../../lab/camera/framing'
import { land } from '../../../lab/land/land'
import { CLIMATES } from '../../../lab/land/climates'
import { life } from '../../../lab/life/life'
import { formShape } from '../../../lab/land/forms'
import { reliefOf } from '../../../lab/land/relief'
import { settleOf } from '../../../lab/land/settle'
import { shapesOf } from '../../../lab/land/shapes'
import type { LabSceneShares, LabStage, LabStep } from '../../../types/lab'
import type { LabLandOptions, LabPlant } from '../../../types/lab/land'

// A computer that runs all tests at once and counts what they cover takes several times as long.
vi.setConfig({ testTimeout: 30_000 })

function setting(options: LabLandOptions = {}, before: (scene: Scene) => void = () => {}) {
  const steps: LabStep[] = []
  const scene = new Scene()
  const shares = scene.userData as LabSceneShares
  shares.setting = { light: 'studio', plain: true }
  before(scene)
  const camera = new PerspectiveCamera()
  camera.position.set(0, 12, 40)
  camera.updateMatrixWorld()
  const stage = { scene, camera, sun: null, controls: { target: new Vector3() }, onFrame: (s: LabStep) => { steps.push(s) } } as unknown as LabStage
  const sky = vi.fn()
  // The same land in every run; a test of a land with no seed says `seed: undefined`.
  const made = land(stage, sky, { seed: 5, ...options })
  const draw = () => { scene.updateMatrixWorld(); scene.onBeforeRender({} as never, scene, camera, null as never, null as never, null as never) }
  const copies = () => (made.group.children.flatMap((o) => o.children) as InstancedMesh[]).filter((o) => o.isInstancedMesh)
  /** Where each plant stands, and how high it is. */
  const places = () => copies().flatMap((mesh) => Array.from({ length: mesh.count }, (_v, i) => { const a = mesh.instanceMatrix.array; return { x: a[i * 16 + 12]!, y: a[i * 16 + 13]!, z: a[i * 16 + 14]!, high: a[i * 16 + 5]!, geometry: mesh.geometry } }))
  return { made, scene, camera, shares, draw, sky, copies, places, steps, ground: made.group.children.find((o) => (o as Mesh).isMesh) as Mesh }
}
const flat = { size: 40, level: null, around: 'hills', seed: 5 } as const

describe('how large an island of the sea is read', () => {
  it('draws small trees on a wide one, so that it is kilometres across and no rock in the sea', () => {
    const metre = (options: LabLandOptions) => setting(options).shares.land!.metre * 8
    expect(metre({ size: 520, form: 'volcano' })).toBeCloseTo(3)
    expect(metre({ size: 520, form: 'volcano', treeHeight: 8 })).toBeCloseTo(8)
    expect(metre({ size: 40, form: 'island' })).toBeCloseTo(5.2)
    expect(metre({ size: 520, form: 'mountains' })).toBeCloseTo(8)
    expect(metre({ size: 520 })).toBeCloseTo(8)
  })
})

describe('the view a scene opens with', () => {
  it('has no tree of a wood right before the camera, and the wood stands on both sides of it', () => {
    const wood = setting({ size: 200, climate: 'meadow', trees: 1, villages: 0, woods: [{ x: 0, z: 20, radius: 60, density: 1 }] })
    wood.draw()
    // The camera stands at 0, 12, 40 and looks at the middle.
    const trees = wood.places().filter((p) => p.high > 4)
    const before = trees.filter((p) => p.z > 0 && p.z < 40 && p.y + p.high > 12 * (p.z / 40))
    expect(before.length).toBeGreaterThan(20)
    for (const p of before) expect(Math.abs(p.x)).toBeGreaterThan(0.35 * p.high)
    // What is looked at from above its tops keeps its trees.
    const above = setting({ size: 200, climate: 'meadow', trees: 1, villages: 0, woods: [{ x: 0, z: 20, radius: 60, density: 1 }] })
    above.camera.position.y = 90
    above.camera.updateMatrixWorld()
    above.draw()
    expect(above.places().some((p) => p.high > 4 && p.z > 25 && p.z < 40 && Math.abs(p.x) < 3)).toBe(true)
  })
})

describe('inland mountains', () => {
  it('are framed from their foot to their summit, so that the camera does not open inside a slope', () => {
    const { made, scene } = setting({ size: 200, form: 'mountains', climate: 'snow' })
    const points = pointsOf(scene)
    expect(Math.max(...points.map((p) => p.y))).toBeGreaterThanOrEqual(made.summit.y * 0.95)
    expect(made.summit.y).toBeGreaterThan(20)
  })
})

describe('an island in its sea', () => {
  it('is what the picture is filled with, not the whole square of water round it', () => {
    // Framed by the water, an island was a speck in the middle of the picture.
    const { scene } = setting({ size: 400, form: 'island', climate: 'tropical' }, (s) => {
      const sea = new Mesh(new BoxGeometry(400, 0.1, 400), new MeshStandardMaterial())
      sea.userData.water = true
      s.add(sea)
      // The scene itself tells the others where its water is, under the same name.
      s.userData.water = () => null
    })
    const points = pointsOf(scene)
    expect(points.length).toBeGreaterThan(0)
    expect(Math.max(...points.map((p) => Math.abs(p.x)))).toBeLessThan(190)
    expect(Math.max(...points.map((p) => p.y))).toBeGreaterThan(20)
  })
  it('leaves the picture to what a page stands on it', () => {
    const { scene } = setting({ size: 400, form: 'island' })
    const house = new Mesh(new BoxGeometry(2, 2, 2), new MeshStandardMaterial())
    scene.add(house)
    expect(Math.max(...pointsOf(scene).map((p) => p.length()))).toBeLessThan(2)
  })
})

describe('people on an island', () => {
  it('live on it where villages are asked for, and nowhere out in the water', () => {
    const at = (villages: number) => {
      const made = setting({ size: 500, form: 'island', climate: 'tropical', villages })
      made.draw()
      const walls = made.places().filter((p) => p.geometry.attributes.leaf!.getX(0) < -1.5)
      return { walls, ground: made.made.heightAt }
    }
    expect(at(0).walls).toHaveLength(0)
    const { walls, ground } = at(0.7)
    expect(walls.length).toBeGreaterThan(10)
    for (const w of walls) {
      expect(Math.max(Math.abs(w.x), Math.abs(w.z))).toBeLessThan(250)
      expect(ground(w.x, w.z)).toBeGreaterThan(0)
    }
  })
})

describe('a village on an island', () => {
  it('is large, and stands as it grew: no two houses on each other and facing every way', () => {
    const made = setting({ size: 500, form: 'island', climate: 'tropical', villages: 0.7 })
    made.draw()
    // The houses are the copies whose shape has walls; each is read with the way it faces.
    const walls = made.copies().filter((m) => m.geometry.attributes.leaf!.getX(0) < -1.5).flatMap((m) => Array.from({ length: m.count }, (_v, i) => { const a = m.instanceMatrix.array; return { x: a[i * 16 + 12]!, z: a[i * 16 + 14]!, turn: Math.atan2(a[i * 16 + 8]!, a[i * 16]!) } }))
    expect(walls.length).toBeGreaterThan(120)
    expect(new Set(walls.map((w) => Math.round(w.turn * 4))).size).toBeGreaterThan(12)
    // By the shore and in the lowland: none on a summit or in a crater.
    for (const w of walls) expect(made.made.heightAt(w.x, w.z)).toBeLessThan(0.08 * 500)
    const metre = made.shares.land!.metre
    for (const [i, a] of walls.entries()) for (const b of walls.slice(i + 1)) expect(Math.hypot(a.x - b.x, a.z - b.z)).toBeGreaterThan(9 * metre)
  })
})

describe('a great island', () => {
  const SIZE = 2000
  /** Whether each place of a net over the square is land, and how high. */
  const heights = (seed: number) => {
    // The form alone: a whole land with its ground and plants took over 5 seconds with coverage on a slow computer.
    const at = formShape('great-island', SIZE, 0, seed).height
    return Array.from({ length: 81 * 81 }, (_v, i) => at(((i % 81) / 80 - 0.5) * SIZE, (Math.floor(i / 81) / 80 - 0.5) * SIZE))
  }
  it('is broad, mountainous in more than one place and has its sea all round, whatever its seed', () => {
    for (const seed of [1, 7, 23]) {
      const h = heights(seed)
      const land = h.filter((y) => y > 0).length / h.length
      expect(land).toBeGreaterThan(0.3)
      expect(land).toBeLessThan(0.75)
      for (let i = 0; i < 81; i++) for (const edge of [i, 80 * 81 + i, i * 81, i * 81 + 80]) expect(h[edge]).toBeLessThan(0)
      // High ground far from the highest: a second range.
      const top = h.indexOf(Math.max(...h))
      const off = (i: number) => Math.hypot((i % 81) - (top % 81), Math.floor(i / 81) - Math.floor(top / 81))
      expect(Math.max(...h.filter((_y, i) => off(i) > 24))).toBeGreaterThan(h[top]! * 0.4)
    }
  })
  it('is not the same island for another seed', () => {
    expect(heights(1)).not.toEqual(heights(2))
  })
})

describe('the relief of a land', () => {
  it('is the page\'s own inside its square and goes on from its edge without a step', () => {
    const at = reliefOf({ ...flat, height: (x, z) => x * 0.1 + z * 0.05 })
    expect(at(10, 4)).toBeCloseTo(1.2)
    for (const z of [-20, -7, 3, 20]) expect(Math.abs(at(20.05, z) - at(20, z))).toBeLessThan(0.05)
  })
  it('rises to hills and higher mountains far off, and to none on a plain', () => {
    const highest = (around: 'plain' | 'hills' | 'mountains') => { const at = reliefOf({ ...flat, around, height: () => 0 }); return Math.max(...Array.from({ length: 200 }, (_v, i) => at(Math.cos(i) * 160, Math.sin(i) * 160))) }
    expect(highest('plain')).toBeLessThan(2)
    expect(highest('hills')).toBeGreaterThan(5)
    expect(highest('mountains')).toBeGreaterThan(20)
  })
  it('goes on as sea where its edge lies under the sea, and as land where it does not', () => {
    const at = reliefOf({ ...flat, level: 0, height: (x) => x * 0.2 })
    for (const far of [30, 80, 200]) { expect(at(-far, 0)).toBeLessThan(0); expect(at(far, 0)).toBeGreaterThan(0) }
  })
  it('goes down under the sea where its floor was drawn at the very level of it, and stays land where there is no sea', () => {
    const sea = reliefOf({ ...flat, level: 0, height: (x) => Math.max(0, x * 0.2) })
    for (const far of [22, 60, 200]) expect(sea(-far, 0)).toBeLessThan(-0.05)
    expect(sea(-20, 0)).toBe(0)
    // At once as deep as water.ts takes that floor to be, or a square of sand shows round it.
    expect(sea(-20.01, 0)).toBeLessThan(-0.02 * flat.size)
    // Where a beach comes out of the sea at the edge there is no such step.
    expect(reliefOf({ ...flat, level: 0, height: (_x, z) => z * 0.2 })(20.01, 0)).toBeGreaterThan(-0.01)
    expect(reliefOf({ ...flat, around: 'plain', height: () => 0 })(-200, 0)).toBeGreaterThanOrEqual(0)
  })
  it('takes what is no number for level ground', () => {
    expect(reliefOf({ ...flat, height: () => NaN })(3, 3)).toBe(0)
  })
  it('makes an island of its own in a sea', () => {
    const at = reliefOf({ ...flat, level: 2, around: 'sea' })
    expect(at(0, 0)).toBeGreaterThan(2)
    expect(at(30, 0)).toBeLessThan(2)
  })
})

describe('the shapes of what grows', () => {
  it.each(['broadleaf', 'conifer', 'palm', 'acacia', 'cactus', 'dead', 'rock', 'tuft'] as LabPlant[])('has a %s for near and one of fewer faces for far, about one unit high', (kind) => {
    const { near, far } = shapesOf(kind)
    expect(far.attributes.position!.count).toBeLessThan(near.attributes.position!.count)
    for (const g of [near, far]) {
      g.computeBoundingBox()
      expect(g.boundingBox!.max.y).toBeGreaterThan(0.6)
      expect(g.boundingBox!.max.y).toBeLessThan(1.25)
      expect([...g.attributes.position!.array].every(Number.isFinite)).toBe(true)
    }
  })
  it('keeps bark in its own colour, and gives the leaves that of the copy', () => {
    const { own, leaf } = shapesOf('broadleaf').near.attributes
    for (let i = 0; i < own!.count; i++) expect(own!.getX(i)).toBe(leaf!.getX(i))
    expect(new Set(own!.array)).toEqual(new Set([0, 1]))
  })
})

describe('fx.land', () => {
  it('says the height of the very ground that is drawn, near and far', () => {
    const { made, ground, scene } = setting({ height: (x, z) => Math.sin(x * 0.3) * 2 + z * 0.1 })
    scene.updateMatrixWorld()
    for (const [x, z] of [[1.234, 5.4], [-13.3, 2.2], [19.9, -19.2], [47, 31], [-120, 88]] as const) {
      const [hit] = new Raycaster(new Vector3(x, 500, z), new Vector3(0, -1, 0)).intersectObject(ground)
      expect(made.heightAt(x, z)).toBeCloseTo(hit!.point.y, 3)
    }
  })
  it('reaches the horizon', () => {
    const { ground } = setting()
    ground.geometry.computeBoundingBox()
    expect(ground.geometry.boundingBox!.max.x).toBeGreaterThan(40 * 8)
  })
  it('plants with the first picture, off what the page has set up, in no water and not where it is told', () => {
    const { draw, places } = setting({ trees: 1, level: 0, height: (x) => 0.6 + x * 0.12, clear: (_x, z) => z > 10 }, (scene) => {
      const house = new Mesh(new BoxGeometry(12, 5, 12), new MeshStandardMaterial())
      house.position.set(8, 2, 0)
      scene.add(house)
    })
    expect(places()).toHaveLength(0)
    draw()
    const all = places()
    expect(all.length).toBeGreaterThan(500)
    for (const p of all) {
      expect(Math.abs(p.x - 8) < 6 && Math.abs(p.z) < 6).toBe(false)
      expect(p.y).toBeGreaterThan(0)
      expect(p.z).toBeLessThanOrEqual(10)
    }
  })
  it('takes a floor of the page for no thing that stands there', () => {
    const { draw, places } = setting({}, (scene) => { scene.add(new Mesh(new BoxGeometry(38, 0.1, 38), new MeshStandardMaterial())) })
    draw()
    expect(places().filter((p) => Math.hypot(p.x, p.z) < 19).length).toBeGreaterThan(50)
  })
  it('draws fewer where the pictures come too slowly', () => {
    const { draw, places, shares } = setting()
    draw()
    const all = places().length
    shares.pace = 0.5
    draw()
    expect(places().length).toBeLessThan(all * 0.6)
  })
  it('is burnt and dug, and is as before at the next start', () => {
    const { made, draw, places } = setting()
    draw()
    const [was, first] = [places().length, made.heightAt(3, 3)]
    made.crater(3, 3, 4)
    draw()
    expect(made.heightAt(3, 3)).toBeLessThan(first - 0.8)
    expect(made.heightAt(3 + 4, 3)).toBeGreaterThan(made.heightAt(3 + 12, 3) - 0.2)
    expect(places().length).toBeLessThan(was)
    made.burn(NaN, 0, 5)
    made.reset()
    draw()
    expect(made.heightAt(3, 3)).toBe(first)
    expect(places()).toHaveLength(was)
  })
  it('has nothing standing in a hole that was dug before the first picture', () => {
    const { made, draw, places } = setting({ trees: 1, grass: 1 })
    made.crater(8, 0, 6)
    draw()
    expect(places().filter((p) => Math.hypot(p.x - 8, p.z) < 3 && p.high > 0.5)).toEqual([])
  })
  it('lets a herd begin beside what the page has set up, and in the same places at each start', () => {
    const { scene, draw, steps } = setting({ trees: 0 }, (s) => { s.add(new Mesh(new BoxGeometry(8, 4, 8), new MeshStandardMaterial())) })
    const again: (() => void)[] = []
    const herd = life({ scene, onFrame: (s: LabStep) => { steps.push(s) }, onRestart: (r: () => void) => { again.push(r) } } as unknown as LabStage, { kind: 'sheep', count: 20, spread: 8 })
    const begin = () => { for (const s of steps) s(0, 0); return herd.members.map((m) => [m.x, m.z] as const) }
    begin()
    // The rocks come with the first picture, and the herd then makes room for them.
    draw()
    const first = herd.members.map((m) => [m.x, m.z] as const)
    expect(first.filter(([x, z]) => Math.abs(x) < 4 && Math.abs(z) < 4)).toEqual([])
    const { land: made } = scene.userData as LabSceneShares
    for (const [x, z] of first) expect(made!.stands!(x, z, 0)).toBe(false)
    for (const r of again) r()
    expect(begin()).toEqual(first)
  })
  it('does not take a look from above, as the rain has, for its first picture: that has no background, and the sky stayed black', () => {
    const a = setting()
    const own = a.scene.background
    a.scene.background = null
    a.scene.onBeforeRender({} as never, a.scene, new PerspectiveCamera(), null as never, null as never, null as never)
    a.scene.background = own
    a.draw()
    expect(a.sky).toHaveBeenCalledTimes(1)
  })
  it('makes a sky that suits it only where the page has neither sky nor background', () => {
    const a = setting({ climate: 'moon' })
    a.draw(); a.draw()
    expect(a.sky).toHaveBeenCalledTimes(1)
    expect(a.sky.mock.calls[0]![1]).toMatchObject(CLIMATES.moon.sky)
    const night = setting({}, (scene) => { (scene.userData as LabSceneShares).setting = { light: 'night', plain: true } })
    night.draw()
    expect(night.sky.mock.calls[0]![1]).toMatchObject({ stars: 0.8 })
    const own = setting({}, (scene) => { (scene.userData as LabSceneShares).setting = { light: 'studio', plain: false } })
    own.draw()
    expect(own.sky).not.toHaveBeenCalled()
  })
  it.each([1, -1])('draws a crest that runs across its squares as a line and not as the teeth of a saw: %s', (way) => {
    const { made } = setting({ size: 100, height: (x: number, z: number) => 20 - Math.abs(x - way * z) })
    for (let x = -20; x <= 20; x += 0.37) expect(made.heightAt(x, way * x)).toBeCloseTo(20, 1)
  })
  it('is what the camera is framed by only where there is nothing else', () => {
    const { scene } = setting()
    expect(pointsOf(scene).length).toBeGreaterThan(0)
    const ball = new Mesh(new SphereGeometry(1), new MeshStandardMaterial())
    scene.add(ball)
    expect(Math.max(...pointsOf(scene).map((p) => p.length()))).toBeLessThan(1.1)
  })
  it('bears what a model writes', () => {
    expect(() => setting({ size: -4, trees: 'many', climate: 'constructor', around: 'lake', seed: NaN, treeHeight: 0 } as unknown as LabLandOptions).draw()).not.toThrow()
    expect(() => setting(null as unknown as LabLandOptions).draw()).not.toThrow()
  })
  it('grows nothing on the moon', () => {
    const { draw, copies } = setting({ climate: 'moon', rocks: 0 })
    draw()
    expect(copies()).toHaveLength(0)
  })
})

describe('a land in a world', () => {
  it('is solid as it is drawn: things lie on its hills, and fall into what is dug', async () => {
    const { ready, floor } = await (async () => {
      const { default: RAPIER } = await import('@dimforge/rapier3d-compat')
      await RAPIER.init()
      const { worldOf } = await import('../../../lab/physics/world')
      const { made, scene, steps, shares } = setting({ height: (x) => x * 0.05 + 2 })
      const stage = { scene, onFrame: (s: LabStep) => { steps.push(s) }, onRestart: () => {}, controls: { target: new Vector3() } } as unknown as LabStage
      const world = worldOf(Promise.resolve(RAPIER), stage)
      const ball = new Mesh(new SphereGeometry(0.5), new MeshStandardMaterial())
      ball.position.set(4, 5, 0)
      scene.add(ball)
      world.add(ball, { material: 'wood' })
      await new Promise((r) => setTimeout(r, 20))
      for (let i = 0; i < 60; i++) for (const s of steps) s(1 / 60, i / 60)
      return { ready: ball.position.y, floor: made.heightAt(ball.position.x, ball.position.z), shares }
    })()
    expect(ready).toBeGreaterThan(floor + 0.3)
    expect(ready).toBeLessThan(floor + 1)
  })
})

describe('trees that are knocked over', () => {
  it('lie down the way they were pushed, only near the place, and stand again after a reset', () => {
    const { made, shares, draw, copies, steps } = setting({ size: 40, trees: 1, rocks: 0, grass: 0, height: () => 0 })
    const upright = () => copies().flatMap((mesh) => Array.from({ length: mesh.count }, (_v, i) => { const a = mesh.instanceMatrix.array; return { x: a[i * 16 + 12]!, z: a[i * 16 + 14]!, up: a[i * 16 + 5]! / Math.hypot(a[i * 16 + 4]!, a[i * 16 + 5]!, a[i * 16 + 6]!), goes: a[i * 16 + 4]! } }))
    const run = (from: number, to: number) => { for (let t = from; t < to; t += 0.05) for (const s of steps) s(0.05, t); draw() }
    run(0, 0.1)
    const before = upright().filter((t) => t.up < 0.5).length
    shares.land!.fell!(0, 0, 12, 1, 0)
    run(0.1, 3)
    const lying = upright().filter((t) => t.up < 0.5)
    expect(lying.length).toBeGreaterThan(before)
    for (const t of lying) { expect(Math.hypot(t.x, t.z)).toBeLessThanOrEqual(12.001); expect(t.goes).toBeGreaterThan(0) }
    // What is felled can still be burnt, or lose its ground to a crater.
    made.crater(0, 0, 13)
    run(3, 3.1)
    expect(upright().filter((t) => t.up < 0.5 && Math.hypot(t.x, t.z) < 12)).toHaveLength(0)
    made.reset()
    run(3.1, 3.2)
    expect(upright().filter((t) => t.up < 0.5)).toHaveLength(before)
  })
})

describe('forests and rocks where a page asks for them', () => {
  const trees = (options: LabLandOptions) => { const at = setting({ size: 200, grass: 0, rocks: 0, seed: 5, ...options }); at.draw(); return at.places() }
  const within = (places: { x: number; z: number }[], x: number, z: number, r: number) => places.filter((p) => Math.hypot(p.x - x, p.z - z) < r).length
  it('stands a forest there, thicker the denser it is said to be', () => {
    const at = (density: number) => within(trees({ trees: 0, woods: [{ x: 40, z: -30, radius: 30, density }] }), 40, -30, 30)
    expect(at(1)).toBeGreaterThan(130)
    expect(at(0.3)).toBeGreaterThan(30)
    expect(at(0.3)).toBeLessThan(at(1) * 0.6)
  })
  it('is of the kind asked for, though the climate has none', () => {
    const palms = trees({ climate: 'meadow', trees: 0, woods: [{ x: 0, z: 0, radius: 30, kind: 'palm' }] })
    expect(palms.length).toBeGreaterThan(50)
    expect(new Set(palms.map((p) => p.geometry.attributes.position!.count)).size).toBeLessThanOrEqual(2)
  })
  it('strews outcrops of rock there', () => {
    expect(within(trees({ trees: 0, outcrops: [{ x: -40, z: 20, radius: 25 }] }), -40, 20, 25)).toBeGreaterThan(40)
  })
  it('ends its woods below the tops of high mountains, sooner where it is cold, and not on hills', () => {
    const rises = (climate: 'snow' | 'meadow', high: number) => {
      const height = (x: number, z: number) => high * Math.max(0, 1 - Math.hypot(x, z) / 200)
      const s = setting({ size: 400, trees: 1, rocks: 0, grass: 0, climate, height, treeHeight: 8 })
      s.draw()
      return s.places().filter((p) => Math.hypot(p.x, p.z) < 200).map((p) => height(p.x, p.z) / high)
    }
    expect(Math.max(...rises('snow', 200))).toBeLessThan(0.62)
    expect(Math.max(...rises('meadow', 200))).toBeLessThan(0.8)
    expect(Math.max(...rises('meadow', 60))).toBeGreaterThan(0.85)
  })
  it('gives more trees for more, right up to 1', () => {
    expect(trees({ trees: 1 }).length).toBeGreaterThan(trees({ trees: 0.65 }).length * 1.2)
  })
  it('takes a density that is no number for the usual one, and keeps the other patches', () => {
    const places = trees({ trees: 0, woods: [{ x: 40, z: 0, radius: 30, density: NaN }, { x: -40, z: 0, radius: 30 }] })
    for (const x of [40, -40]) expect(within(places, x, 0, 30)).toBeGreaterThan(50)
  })
  it('is not undone by what is no patch', () => {
    expect(() => trees({ woods: [null, { x: NaN, z: 0, radius: 3 }, { x: 0, z: 0, radius: -1 }] as never, outcrops: 'here' as never })).not.toThrow()
  })
})

describe('the colours of the ground', () => {
  it('are no lighter than any ground is, but for snow', async () => {
    const { grounded } = await import('../../../lab/stage/tones')
    const out = grounded({ sand: '#f4ecd7', grass: '#5b8e4a', snow: '#ffffff' })
    const light = (c: unknown) => { const k = new Color(c as string); return 0.2126 * k.r + 0.7152 * k.g + 0.0722 * k.b }
    expect(light(out.sand)).toBeCloseTo(0.55, 1)
    expect([out.grass, out.snow]).toEqual(['#5b8e4a', '#ffffff'])
  })
})

describe('a land with no seed said', () => {
  const at = (options: LabLandOptions, drawn: number) => {
    const random = vi.spyOn(Math, 'random').mockReturnValue(drawn)
    const { made } = setting({ size: 400, form: 'island', seed: undefined, ...options })
    random.mockRestore()
    return Array.from({ length: 41 }, (_v, i) => made.heightAt(i * 8 - 160, i * 3 - 60))
  }
  it('is another every time', () => {
    expect(at({}, 0.1)).not.toEqual(at({}, 0.7))
  })
  it('is the same every time in an experiment of the Lab, which brings its own seed', () => {
    vi.stubGlobal('labSeed', 12)
    expect(at({}, 0.1)).toEqual(at({}, 0.7))
    expect(at({}, 0.1)).toEqual(at({ seed: 12 }, 0.1))
    vi.unstubAllGlobals()
  })
  it('is the same every time where a seed is said, also a seed of none', () => {
    expect(at({ seed: 12 }, 0.1)).toEqual(at({ seed: 12 }, 0.7))
    expect(at({ seed: 0 }, 0.1)).toEqual(at({ seed: 0 }, 0.7))
  })
})

describe('more houses than there is room for', () => {
  it('are thinned in every village of an island, and none is left empty', () => {
    const settled = settleOf({ size: 600, seed: 5, villages: 1, isle: true, level: 0, town: 0, metre: 0.4, height: () => 8 } as never)
    const flat = { heightAt: () => 8, slopeAt: () => 0 }
    const homes = (most: number) => settled.houses(most, flat, () => true)
    const all = homes(100_000)
    const few = homes(Math.floor(all.length / 3))
    expect(few).toHaveLength(Math.floor(all.length / 3))
    // What stands at the end of the list, the last village, has its share too.
    const last = all.slice(-40)
    expect(few.filter((h) => last.some((l) => l.x === h.x && l.z === h.z)).length).toBeGreaterThan(5)
  })
})

describe('a fire on land that a blast has been over', () => {
  it('does not catch where the ground is burnt or dug, and catches beyond', () => {
    const { made, shares } = setting({ size: 400, trees: 1 })
    made.burn(0, 0, 60)
    made.ignite(0, 0)
    expect(made.burning).toBe(0)
    made.reset()
    made.ignite(0, 0)
    expect(made.burning).toBe(1)
    made.reset()
    shares.land!.crater!(0, 0, 20)
    made.ignite(30, 0)
    expect(made.burning).toBe(0)
    made.ignite(120, 0)
    expect(made.burning).toBe(1)
  })
})

describe('the trees of a land in a quake', () => {
  it('are thrown to and fro, and soon still again', () => {
    const s = setting({ trees: 0.6 })
    s.draw()
    const stand = s.copies()[0]!
    const shader = { uniforms: {} as Record<string, { value: { x: number; y: number } }>, vertexShader: '', fragmentShader: '' }
    ;(stand.material as Material).onBeforeCompile(shader as never, {} as never)
    const bent = (time: number) => { for (const step of s.steps) step(0.1, time); return Math.hypot(shader.uniforms.sway!.value.x, shader.uniforms.sway!.value.y) }
    expect(bent(1)).toBe(0)
    s.shares.field!.shake(3, 0.1)
    expect(bent(1.1)).toBeGreaterThan(0.05)
    for (let t = 0; t < 30; t++) bent(1.2 + t / 10)
    expect(bent(5)).toBe(0)
  })
})
