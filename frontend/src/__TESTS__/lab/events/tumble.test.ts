import { BoxGeometry, Mesh, MeshStandardMaterial, Quaternion, Scene, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { tumbleOf } from '../../../lab/events/tumble'
import type { LabSceneShares } from '../../../types/lab'
import type { LabLoose } from '../../../types/lab/physics'

/** Pieces let go over a ground, in metres. */
function made(shares: Partial<LabSceneShares> = {}, metre = 1, stands: Mesh[] = []) {
  const scene = new Scene()
  scene.userData = shares
  if (stands.length) scene.add(...stands)
  const all = tumbleOf(scene, () => metre)
  const drop = (size: [number, number, number], at: [number, number, number], more: { turn?: [number, number, number]; speed?: [number, number, number]; floats?: boolean } = {}) => {
    const mesh = new Mesh(new BoxGeometry(...size))
    mesh.position.set(...at)
    if (more.turn) mesh.rotation.set(...more.turn)
    all.add(mesh, new Vector3(...size).multiplyScalar(0.5), new Vector3(...(more.speed ?? [0, 0, 0])), new Vector3(), more.floats ?? false, 0)
    return mesh
  }
  let time = 0
  const run = (seconds: number, each = () => {}) => { for (let t = 0; t < seconds; t += 1 / 60) { time += 1 / 60; all.step(1 / 60, time); each() } }
  return { all, drop, run }
}
const land = (heightAt: (x: number, z: number) => number) => ({ land: { size: 200, level: null, metre: 1, dug: 0, heightAt } }) as unknown as Partial<LabSceneShares>
/** The lowest corner of a box over its ground. */
const lowest = (mesh: Mesh, ground: (x: number, z: number) => number = () => 0) => {
  const { width, height, depth } = (mesh.geometry as BoxGeometry).parameters
  let least = Infinity
  for (const x of [-1, 1]) for (const y of [-1, 1]) for (const z of [-1, 1]) {
    const p = new Vector3((x * width) / 2, (y * height) / 2, (z * depth) / 2).applyQuaternion(mesh.quaternion).add(mesh.position)
    least = Math.min(least, p.y - ground(p.x, p.z))
  }
  return least
}
const flatness = (mesh: Mesh, up = new Vector3(0, 1, 0)) => Math.max(...[[1, 0, 0], [0, 1, 0], [0, 0, 1]].map(([x, y, z]) => Math.abs(new Vector3(x, y, z).applyQuaternion(mesh.quaternion).dot(up))))

describe('a piece of a house that falls', () => {
  it('comes to lie on one of its faces, on the ground and not in it, however it was turned', () => {
    for (const turn of [[0.3, 0, 0.2], [1.1, 0.4, 0.7], [0.8, 2, 0.8], [2, 1, 3]] as [number, number, number][]) {
      const { drop, run } = made()
      const mesh = drop([3, 0.3, 1.5], [0, 5, 0], { turn })
      run(9)
      expect(flatness(mesh)).toBeGreaterThan(0.99)
      expect(lowest(mesh)).toBeGreaterThan(-0.06)
      expect(lowest(mesh)).toBeLessThan(0.06)
      const was = mesh.position.clone()
      run(2)
      expect(mesh.position.distanceTo(was)).toBe(0)
    }
  })
  it('falls as fast as all falls, and slower on the moon', () => {
    const fall = (shares: Partial<LabSceneShares>) => {
      const { drop, run } = made(shares)
      const mesh = drop([1, 1, 1], [0, 20, 0])
      run(1)
      return 20 - mesh.position.y
    }
    expect(fall({})).toBeCloseTo(4.9, 0)
    expect(fall({ gravity: 1.62 })).toBeCloseTo(0.81, 1)
  })
  it('does not stay standing on its end', () => {
    const { drop, run } = made()
    const post = drop([0.4, 4, 0.4], [0, 2.2, 0])
    run(8)
    expect(post.position.y).toBeLessThan(0.6)
  })
  it('lies along a slope it can hold to, and slides down one it cannot', () => {
    const slope = (steep: number) => {
      const ground = (x: number) => -x * steep
      const { drop, run } = made(land(ground))
      const mesh = drop([2, 0.4, 2], [0, 2, 0])
      run(5)
      return { x: mesh.position.x, gap: lowest(mesh, ground) }
    }
    const gentle = slope(0.25)
    expect(gentle.x).toBeLessThan(2.5)
    expect(Math.abs(gentle.gap)).toBeLessThan(0.15)
    expect(slope(1.1).x).toBeGreaterThan(12)
  })
  it('is never lost to a sum that has no answer', () => {
    const { drop, run } = made(land((x, z) => 3 * Math.sin(x) * Math.cos(z)))
    const some = Array.from({ length: 60 }, (_v, i) => drop([0.1 + (i % 5), 0.05, 0.1 + (i % 3)], [i % 7, 4 + (i % 9), i % 4], { turn: [i, i * 2, i * 3], speed: [i % 11, 3, -(i % 6)] }))
    run(8, () => { for (const m of some) if (!Number.isFinite(m.position.lengthSq() + m.quaternion.lengthSq())) throw new Error('lost') })
    for (const m of some) expect(m.quaternion.length()).toBeCloseTo(1, 5)
  })
})

describe('the pieces of a whole house', () => {
  it('make a heap, wider than it is high and higher than one piece', () => {
    const { drop, run } = made()
    const some = Array.from({ length: 60 }, (_v, i) => drop([1.6, 0.6, 1.2], [(i % 4) - 1.5, 1 + 0.7 * (i % 15), Math.floor(i / 4) % 3 - 1], { turn: [i, i, 0], speed: [Math.sin(i), 0, Math.cos(i)] }))
    run(12)
    const top = Math.max(...some.map((m) => m.position.y))
    const wide = Math.max(...some.map((m) => Math.hypot(m.position.x, m.position.z)))
    expect(top).toBeGreaterThan(0.8)
    expect(top).toBeLessThan(wide)
  })
  it('float off as water comes, those that lay under others too', () => {
    const shares: Partial<LabSceneShares> = {}
    const { drop, run } = made(shares)
    const some = Array.from({ length: 12 }, (_v, i) => drop([1, 0.5, 1], [0.2 * (i % 3), 1 + i * 0.6, 0], { floats: true }))
    run(8)
    shares.water = () => ({ top: 3, depth: 3, land: 0, runX: 2, runZ: 0, flood: true })
    run(8)
    for (const m of some) {
      expect(m.position.y).toBeGreaterThan(2)
      expect(m.position.x).toBeGreaterThan(5)
    }
  })
})

describe('beside what the page has standing', () => {
  const slab = (size: [number, number, number], x: number, y: number, z: number) => { const m = new Mesh(new BoxGeometry(...size), new MeshStandardMaterial()); m.position.set(x, y, z); return m }
  it('lies on a roof it falls on, and against a wall it is thrown at', () => {
    const { drop, run } = made({}, 1, [slab([6, 0.4, 6], 0, 3, 0), slab([0.5, 6, 6], 20, 3, 0)])
    const [above, thrown] = [drop([1, 0.4, 1], [0, 8, 0]), drop([1, 0.4, 1], [14, 2, 0], { speed: [12, 1, 0] })]
    run(5)
    expect(lowest(above)).toBeCloseTo(3.2, 1)
    expect(thrown.position.x).toBeLessThan(19.8)
    expect(lowest(thrown)).toBeLessThan(0.3)
  })
})

describe('in a scene with a world', () => {
  it('are things of it, and lie on the drawn ground where the world has none', () => {
    const specs: LabLoose[] = []
    const back = vi.fn()
    const { all, drop, run } = made({ world: { loose: (spec: LabLoose) => { specs.push(spec); return { thing: null, free: () => {}, back } } } as never })
    const mesh = drop([1, 0.5, 2], [0, 3, 0])
    all.add(new Mesh(new BoxGeometry(1, 1, 1)), new Vector3(0.5, 0.5, 0.5), new Vector3(), new Vector3(), true, 0.01)
    run(0.1)
    expect(specs).toHaveLength(2)
    expect(specs[0]!.size.toArray()).toEqual([1, 0.5, 2])
    expect(specs.map((s) => s.material)).toEqual(['brick', 'wood'])
    specs[0]!.write(new Vector3(4, -50, 0), new Quaternion())
    run(4)
    expect(back).toHaveBeenCalledTimes(1)
    expect(mesh.position.x).toBe(4)
    expect(lowest(mesh)).toBeCloseTo(0, 1)
  })
})
