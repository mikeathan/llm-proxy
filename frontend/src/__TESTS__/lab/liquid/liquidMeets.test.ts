import { BoxGeometry, Mesh, MeshStandardMaterial } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { liquid } from '../../../lab/liquid/liquid'
import type { LabSceneShares } from '../../../types/lab'
import type { LabLiquidOptions } from '../../../types/lab/liquid'
import { labStage } from '../../helpers/labStage'

function setting(options: LabLiquidOptions, before: (shares: LabSceneShares) => void = () => {}) {
  const { stage, run, scene, shares } = labStage()
  before(shares)
  const made = liquid(stage, { size: 40, cells: 80, ...options })
  /** The strand is the last thing that was put into the scene. */
  return { made, run, scene, shares, strand: () => scene.children[scene.children.length - 1] as Mesh }
}
const slope = (x: number) => 8 - x * 0.4

describe('a strand poured from a height', () => {
  it('lands later, and only then lies on the ground', () => {
    const { made, run, strand } = setting({ kind: 'honey', ground: () => 0 }, (shares) => { shares.gravity = 10 })
    made.source(0, 0, { from: 20, radius: 1 })
    run(1)
    expect(strand().visible).toBe(true)
    expect(made.depthAt(0, 0)).toBe(0)
    run(2)
    expect(made.depthAt(0, 0)).toBeGreaterThan(0)
  })
  it('falls to its end when it is shut, and may be opened again', () => {
    const { made, run, strand } = setting({ kind: 'honey', ground: () => 0 }, (shares) => { shares.gravity = 10 })
    const source = made.source(0, 0, { from: 20, radius: 1 })
    run(3)
    source.rate = 0
    run(1)
    expect(strand().visible).toBe(true)
    run(1.5)
    expect(strand().visible).toBe(false)
    source.rate = 1
    run(0.5)
    expect(strand().visible).toBe(true)
  })
  it.each([{ radius: 0 }, { rate: -1 }, { rate: NaN }, { x: NaN }])('keeps its shape in numbers when a page sets %o', (to) => {
    const { made, run, strand } = setting({ kind: 'honey', ground: () => 0 })
    const source = made.source(0, 0, { from: 10, radius: 1 })
    run(0.5)
    Object.assign(source, to)
    run(0.5)
    expect((strand().geometry.attributes.position!.array as Float32Array).every(Number.isFinite)).toBe(true)
  })
  it('is there already in a picture that was run ahead, and gone after a reset', () => {
    const { made, strand } = setting({ kind: 'honey', ground: () => 0 })
    made.source(0, 0, { from: 20, radius: 1 })
    made.run(2)
    expect(strand().visible).toBe(true)
    expect(made.depthAt(0, 0)).toBeGreaterThan(0)
    made.reset()
    expect(strand().visible).toBe(false)
    expect(made.depthAt(0, 0)).toBe(0)
  })
})

describe('a thick liquid and what the page has built', () => {
  const block = (scene: ReturnType<typeof labStage>['scene'], size: [number, number, number], at: [number, number, number]) => {
    const mesh = new Mesh(new BoxGeometry(...size), new MeshStandardMaterial())
    mesh.position.set(...at)
    scene.add(mesh)
    return mesh
  }
  it.each(['lava', 'mud', 'honey'] as const)('%s goes round a wall, and not through it, also one that is set there later', (kind) => {
    const { made, run, scene } = setting({ kind, ground: slope })
    block(scene, [2, 9, 10], [4, slope(4) + 4, 0])
    made.source(-6, 0, { rate: 6, radius: 2 })
    run(0.3)
    made.run(60)
    expect(made.depthAt(4, 0)).toBe(0)
    expect(made.depthAt(0, 0)).toBeGreaterThan(0)
    expect(Math.max(...Array.from({ length: 16 }, (_v, k) => made.depthAt(4, k + 5.7)), ...Array.from({ length: 16 }, (_v, k) => made.depthAt(4, -k - 5.7)))).toBeGreaterThan(0)
  })
  it('goes below a bridge', () => {
    const { made, run, scene } = setting({ kind: 'mud', ground: slope })
    block(scene, [2, 0.5, 14], [2, slope(2) + 4, 0])
    made.source(-6, 0, { rate: 6, radius: 2 })
    run(0.3)
    made.run(40)
    expect(made.depthAt(2, 0)).toBeGreaterThan(0)
  })
})

describe('a thick liquid and what stands in its way', () => {
  const land = (fell: () => void, burn: () => void) => (shares: LabSceneShares) => { shares.land = { size: 40, level: null, metre: 1, dug: 0, heightAt: slope, fell, burn } }
  it.each([['mud', 1, 0], ['lava', 0, 1], ['honey', 0, 0]] as const)('of the kind %s fells trees or burns them, or leaves them', (kind, fells, burns) => {
    const [fell, burn] = [vi.fn(), vi.fn()]
    const { made, run } = setting({ kind }, land(fell, burn))
    made.source(-14, 0, { rate: 3 })
    run(5)
    expect([Math.sign(fell.mock.calls.length), Math.sign(burn.mock.calls.length)]).toEqual([fells, burns])
    // Down the slope.
    if (fells) expect(fell.mock.calls.reduce((sum, call) => sum + (call as number[])[3]!, 0)).toBeGreaterThan(0)
  })

  const town = (height: number, metre: number) => {
    const house = { x: -6, z: 0, width: 4, depth: 4, turn: 0.3, height }
    const hit = vi.fn((_x: number, _z: number, _radius: number, _power?: number) => [])
    const before = (shares: LabSceneShares) => { Object.assign(shares, { metre, city: { ground: { half: 20, open: true, dug: 0, heightAt: slope }, standing: [house], changed: new Set(), wash: hit } }) }
    return { house, hit, before }
  }
  it('goes round a house, and over the place once the house is down', () => {
    const { house, before } = town(10, 1)
    const { made, run } = setting({ kind: 'mud' }, before)
    made.source(-14, 0, { rate: 3 })
    run(12)
    expect(made.depthAt(-6, 0)).toBe(0)
    expect(Math.max(made.depthAt(-6, 3.5), made.depthAt(-6, -3.5), made.depthAt(-9, 0))).toBeGreaterThan(0)
    house.height = 0
    run(6)
    expect(made.depthAt(-6, 0)).toBeGreaterThan(0)
  }, 30_000) // eighteen simulated seconds: a third of a second on a developer machine, over 5 s on a slow CI runner
  it('brings a house down where it is deep in metres, and not where it is shallow or light', () => {
    const power = ([['mud', 0.1], ['mud', 10], ['honey', 0.1]] as const).map(([kind, metre]) => {
      const { hit, before } = town(10, metre)
      const { made, run } = setting({ kind }, before)
      made.source(-14, 0, { rate: 3 })
      run(12)
      return Math.max(0, ...hit.mock.calls.map((call) => call[3] ?? 1))
    })
    expect(power[0]).toBeGreaterThan(0.6)
    expect(power.slice(1)).toEqual([0, 0])
  }, 30_000) // thirty-six simulated seconds: half a second on a developer machine, 4 to 6 s on a CI runner, where the default is 5
  it('tells the rest of the scene where it is, how fast and how heavy', () => {
    const { made, run, shares } = setting({ kind: 'mud', ground: slope })
    made.source(-14, 0)
    run(4)
    const at = shares.liquids![0]!
    const here = at(-13, 0)!
    expect(here.top - here.floor).toBeCloseTo(here.depth, 3)
    expect(here.runX).toBeGreaterThan(0)
    expect(here.dense).toBe(1700)
    // Only what cools is hot: wood does not burn in mud.
    expect([here.heat, made.heatAt(-13, 0)]).toEqual([0, 0])
    expect([at(15, 15), at(100, 0)]).toEqual([null, null])
  })
})
