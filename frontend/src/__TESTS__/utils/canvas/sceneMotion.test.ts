import { describe, expect, it } from 'vitest'
import { Mesh } from 'three'
import { parseScene } from '../../../utils/canvas/scene'
import { buildWorld, frameOf } from '../../../utils/canvas/sceneWorld'
import { SCENE_MAX_SPEED } from '../../../constants/canvas'
import type { Scene } from '../../../types/canvas'

const scene = (objects: unknown[]): Scene => {
  const r = parseScene(JSON.stringify({ objects }))
  if (!r.ok) throw new Error(r.problem)
  return r.scene
}

describe('scene motion: the format', () => {
  it('reads spin as three speeds or one number for the vertical axis, and orbit as one speed', () => {
    const s = scene([{ shape: 'box', spin: [10, 20, 30], orbit: 45 }, { shape: 'box', spin: 90 }, { shape: 'box' }])
    expect(s.objects.map((o) => [o.spin, o.orbit])).toEqual([[[10, 20, 30], 45], [[0, 90, 0], 0], [[0, 0, 0], 0]])
  })
  it('clamps a speed so nothing strobes, and takes anything that is not a number as no motion', () => {
    const s = scene([{ shape: 'box', spin: [9999, -9999, 'fast'], orbit: 1e9 }, { shape: 'box', spin: 'x', orbit: null }, { shape: 'box', spin: [1, 2], orbit: Number.NaN }])
    expect(s.objects[0]).toMatchObject({ spin: [SCENE_MAX_SPEED, -SCENE_MAX_SPEED, 0], orbit: SCENE_MAX_SPEED })
    expect(s.objects[1]).toMatchObject({ spin: [0, 0, 0], orbit: 0 })
    expect(s.objects[2]).toMatchObject({ spin: [0, 0, 0], orbit: 0 })
  })
})

describe('scene motion: pose', () => {
  const meshOf = (w: ReturnType<typeof buildWorld>, i: number) => w.world.children.filter((c): c is Mesh => c instanceof Mesh)[i] as Mesh
  it('says whether anything moves', () => {
    expect(buildWorld(scene([{ shape: 'box' }])).moving).toBe(false)
    expect(buildWorld(scene([{ shape: 'box', spin: 5 }])).moving).toBe(true)
    expect(buildWorld(scene([{ shape: 'box', orbit: 5, position: [2, 0, 0] }])).moving).toBe(true)
  })
  it('puts a solid where its speed and the time say, the same every time, and pose(0) is where it started', () => {
    const w = buildWorld(scene([{ shape: 'sphere', position: [4, 1, 0], orbit: 90, rotation: [0, 10, 0], spin: [0, 20, 0] }, { shape: 'box', position: [1, 2, 3] }]))
    w.pose(1)
    const p = meshOf(w, 0)
    // A quarter turn about the vertical axis takes (4,0) to (0,-4), by the same convention as the camera's turn.
    expect(p.position.x).toBeCloseTo(0)
    expect(p.position.y).toBeCloseTo(1)
    expect(p.position.z).toBeCloseTo(-4)
    expect(p.rotation.y).toBeCloseTo((10 + 20) * Math.PI / 180)
    w.pose(5)
    w.pose(1)
    expect(p.position.z).toBeCloseTo(-4)
    w.pose(0)
    expect([p.position.x, p.position.z]).toEqual([4, 0])
    expect(meshOf(w, 1).position.toArray()).toEqual([1, 2, 3])
  })
})

describe('scene motion: framing', () => {
  it('frames the whole circle of an orbiting solid, not where it starts', () => {
    const still = frameOf(buildWorld(scene([{ shape: 'sphere', size: 2 }, { shape: 'sphere', size: 1, position: [10, 0, 0] }])).world)
    const orbiting = frameOf(buildWorld(scene([{ shape: 'sphere', size: 2 }, { shape: 'sphere', size: 1, position: [10, 0, 0], orbit: 30 }])).world)
    expect(orbiting.radius).toBeGreaterThan(still.radius)
    expect(orbiting.radius).toBeGreaterThanOrEqual(10)
    expect(Math.hypot(orbiting.centre.x, orbiting.centre.z)).toBeLessThan(1)
  })
  it('frames the sphere a spinning solid sweeps, so a tall bar that turns on its side does not clip', () => {
    const bar = { shape: 'box', size: [0.2, 6, 0.2] }
    const still = frameOf(buildWorld(scene([bar])).world)
    const spinning = frameOf(buildWorld(scene([{ ...bar, spin: [0, 0, 90] }])).world)
    expect(spinning.radius).toBeGreaterThan(still.radius * 1.5)
  })
  it('does not call a solid on the vertical axis moving because it orbits', () => {
    expect(buildWorld(scene([{ shape: 'sphere', orbit: 30 }])).moving).toBe(false)
    expect(buildWorld(scene([{ shape: 'sphere', orbit: 30, spin: 10 }])).moving).toBe(true)
  })
  it('counts an orbit in a crowded scene by its whole circle: the same solid standing still at its start is framed, orbiting it is a far-off speck', () => {
    const near = Array.from({ length: 14 }, (_, i) => ({ shape: 'box', position: [i % 4, 0, Math.floor(i / 4)] }))
    const standing = buildWorld(scene([...near, { shape: 'sphere', position: [6, 0, 0] }])).world
    const orbiting = buildWorld(scene([...near, { shape: 'sphere', position: [6, 0, 0], orbit: 20 }])).world
    expect(frameOf(standing).cropped).toBe(0)
    expect(frameOf(orbiting).cropped).toBe(1)
  })
})
