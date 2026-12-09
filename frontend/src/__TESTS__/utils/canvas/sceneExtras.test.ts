import { Box3, Group, Mesh } from 'three'
import { describe, expect, it } from 'vitest'
import { SCENE_MAX_DEPTH, SCENE_MAX_LABELS, SCENE_MAX_OBJECTS, SCENE_MAX_POINTS, SCENE_MAX_TEXT } from '../../../constants/canvas'
import type { Scene, SceneObject } from '../../../types/canvas'
import { parseScene } from '../../../utils/canvas/scene'
import { buildWorld, frameOf } from '../../../utils/canvas/sceneWorld'

// The extras a message about a scene is taught (ADR-0129): groups, labels, paths, outlines, profiles, tubes and charts. Parsing needs no WebGL, and neither does
// building the world: these are plain three.js objects.
const read = (objects: unknown[], extra: object = {}): Scene => {
  const r = parseScene(JSON.stringify({ ...extra, objects }))
  if (!r.ok) throw new Error(r.problem)
  return r.scene
}
const first = (o: unknown): SceneObject => read([o]).objects[0] as SceneObject
const flat = (list: readonly SceneObject[]): SceneObject[] => list.flatMap((o) => [o, ...flat(o.children ?? [])])

describe('groups', () => {
  it('holds its own solids, placed in its own frame', () => {
    const g = first({ shape: 'group', position: [5, 0, 0], objects: [{ shape: 'box' }, { shape: 'sphere', position: [1, 0, 0] }] })
    expect(g.shape).toBe('group')
    expect(g.children?.map((c) => c.shape)).toEqual(['box', 'sphere'])
    expect(g.children?.[1]?.position).toEqual([1, 0, 0])
  })
  it('nests only SCENE_MAX_DEPTH deep: what is deeper is not read', () => {
    let deep: unknown = { shape: 'box' }
    for (let i = 0; i < SCENE_MAX_DEPTH + 2; i++) deep = { shape: 'group', objects: [deep] }
    const depthOf = (o: SceneObject): number => 1 + Math.max(0, ...(o.children ?? []).map(depthOf))
    expect(depthOf(first(deep))).toBeLessThanOrEqual(SCENE_MAX_DEPTH + 1)
  })
  it('counts every member against the one budget of solids, so groups cannot get round the cap', () => {
    const members = Array.from({ length: SCENE_MAX_OBJECTS }, () => ({ shape: 'box' }))
    const s = read([{ shape: 'group', objects: members }, { shape: 'group', objects: members }])
    expect(flat(s.objects).length).toBeLessThanOrEqual(SCENE_MAX_OBJECTS)
    expect(s.skipped).toBeGreaterThan(0)
  })
  it('is built as a three.js group of its members, framed as one solid', () => {
    const w = buildWorld(read([{ shape: 'group', position: [10, 0, 0], objects: [{ shape: 'box', position: [0, 0, 3] }] }]))
    const g = w.root.children[0] as Group
    expect(g).toBeInstanceOf(Group)
    expect(g.children[0]).toBeInstanceOf(Mesh)
    expect(frameOf(w.world).centre.x).toBeCloseTo(10, 5)
  })
  it('spins its members as one: the group turns, not each member alone', () => {
    const w = buildWorld(read([{ shape: 'group', spin: 90, objects: [{ shape: 'box', position: [2, 0, 0] }] }]))
    expect(w.moving).toBe(true)
    w.pose(1)
    expect((w.root.children[0] as Group).rotation.y).toBeCloseTo(Math.PI / 2, 5)
  })
})

describe('text', () => {
  it('keeps clean words, drops control characters, and cuts at SCENE_MAX_TEXT', () => {
    expect(first({ shape: 'text', text: '  Hi\u0000\n there ' }).text).toBe('Hi there')
    expect(first({ shape: 'text', text: 'x'.repeat(100) }).text).toHaveLength(SCENE_MAX_TEXT)
  })
  it('leaves out a label with no words, and any past SCENE_MAX_LABELS', () => {
    const s = read([{ shape: 'text' }, { shape: 'text', text: '   ' }, ...Array.from({ length: SCENE_MAX_LABELS + 5 }, (_, i) => ({ shape: 'text', text: `n${i}` }))])
    expect(s.objects).toHaveLength(SCENE_MAX_LABELS)
    expect(s.skipped).toBe(7)
  })
  it('is white unless named', () => {
    expect(first({ shape: 'text', text: 'a' }).color).toBe('#ffffff')
    expect(first({ shape: 'text', text: 'a', color: 'red' }).color).toBe('red')
  })
})

describe('paths', () => {
  const lapOf = (path: unknown, duration?: unknown) => first({ shape: 'sphere', path, duration })
  it('keeps at most 32 finite points and a clamped lap time, and a path of fewer than 2 points is none', () => {
    const many = Array.from({ length: 100 }, (_, i) => [i, 0, 0])
    expect(lapOf(many).path).toHaveLength(32)
    expect(lapOf([[0, 0, 0]]).path).toBeUndefined()
    expect(lapOf([[0, 0, 0], ['x', 1, 1], [1, 1, 1]]).path).toHaveLength(2)
    expect([lapOf(many, 0).duration, lapOf(many, 99999).duration, lapOf(many).duration, lapOf(many, 'x').duration]).toEqual([1, 600, 8, 8])
  })
  it('glides along the loop and is back where it started a lap later', () => {
    const w = buildWorld(read([{ shape: 'sphere', path: [[0, 0, 0], [4, 0, 0], [4, 0, 4]], duration: 6 }]))
    const node = w.root.children[0]!
    const start = node.position.clone()
    w.pose(2)
    expect(node.position.distanceTo(start)).toBeGreaterThan(0.5)
    w.pose(6)
    expect(node.position.distanceTo(start)).toBeLessThan(1e-6)
    w.pose(0)
    expect(node.position.distanceTo(start)).toBeLessThan(1e-6)
  })
  it('is framed along the whole loop, so it never leaves the picture', () => {
    const still = frameOf(buildWorld(read([{ shape: 'sphere' }])).world)
    const gliding = frameOf(buildWorld(read([{ shape: 'sphere', path: [[0, 0, 0], [30, 0, 0], [0, 0, 30]], duration: 6 }])).world)
    expect(gliding.radius).toBeGreaterThan(still.radius * 5)
  })
})

describe('outlines, profiles and tubes', () => {
  it('extrudes an outline of at least 3 points; fewer is not a shape', () => {
    expect(first({ shape: 'extrude', points: [[0, 0], [2, 0], [1, 2]], depth: 0.5 })).toMatchObject({ shape: 'extrude', depth: 0.5 })
    expect(read([{ shape: 'box' }, { shape: 'extrude', points: [[0, 0], [2, 0]] }]).skipped).toBe(1)
  })
  it('lathes a profile of at least 2 points, with a radius that is never negative', () => {
    expect(first({ shape: 'lathe', points: [[-1, 0], [1, 1]] }).points).toEqual([[1, 0], [1, 1]])
    expect(read([{ shape: 'box' }, { shape: 'lathe', points: [[1, 0]] }]).skipped).toBe(1)
  })
  it('tubes a curve of at least 2 points with a positive radius, and drops a repeated point', () => {
    const t = first({ shape: 'tube', points: [[0, 0, 0], [0, 0, 0], [1, 1, 1]], radius: -3 })
    expect(t.points).toEqual([[0, 0, 0], [1, 1, 1]])
    expect(t.radius).toBe(3)
    expect(read([{ shape: 'box' }, { shape: 'tube', points: [[0, 0, 0], [0, 0, 0]] }]).skipped).toBe(1)
  })
  it('bounds every outline to SCENE_MAX_POINTS and ignores a point that is not numbers', () => {
    const pts = Array.from({ length: 500 }, (_, i) => [i, i % 7])
    expect(first({ shape: 'extrude', points: pts }).points).toHaveLength(SCENE_MAX_POINTS)
    expect(first({ shape: 'extrude', points: [[0, 0], ['a', 1], [null, 2], [1, 0], [0, 1]] }).points).toHaveLength(3)
  })
  it('builds three.js geometry for each, with no NaN in it', () => {
    const w = buildWorld(read([
      { shape: 'extrude', points: [[0, 0], [2, 0], [1, 2]], depth: 1 },
      { shape: 'lathe', points: [[0.5, 0], [1, 1], [0.4, 2]] },
      { shape: 'tube', points: [[0, 0, 0], [2, 1, 0], [4, 0, 1]], radius: 0.2 },
    ]))
    for (const m of w.root.children as Mesh[]) {
      const p = m.geometry.attributes.position!
      expect(p.count).toBeGreaterThan(0)
      expect([...p.array].every(Number.isFinite)).toBe(true)
    }
  })
  it('stands an extruded outline up: its points are positions on the ground and depth is height', () => {
    const w = buildWorld(read([{ shape: 'extrude', points: [[0, 0], [4, 0], [4, 4], [0, 4]], depth: 3 }]))
    const box = new Box3().setFromObject(w.root)
    expect(box.max.y).toBeCloseTo(3, 5)
    expect(box.min.y).toBeCloseTo(0, 5)
    expect(box.max.z).toBeCloseTo(4, 5)
  })
})
describe('charts', () => {
  const chart = (c: object) => first({ shape: 'chart', ...c })
  it('draws a bar chart as a group of bars with a label each, the tallest the full height', () => {
    const g = chart({ kind: 'bar', values: [3, 6, 1], labels: ['a', 'b', 'c'], size: [6, 4, 1] })
    expect(g.shape).toBe('group')
    const bars = g.children!.filter((c) => c.shape === 'box')
    expect(bars).toHaveLength(3)
    expect(Math.max(...bars.map((b) => b.size[1]))).toBeCloseTo(4, 5)
    expect(g.children!.filter((c) => c.shape === 'text').map((t) => t.text)).toEqual(['a', 'b', 'c'])
  })
  it('draws a line chart as a tube through the values with a marker each', () => {
    const g = chart({ kind: 'line', values: [1, 3, 2] })
    expect(g.children!.filter((c) => c.shape === 'tube')).toHaveLength(1)
    expect(g.children!.filter((c) => c.shape === 'sphere')).toHaveLength(3)
  })
  it('draws a pie as wedges that together turn a whole circle', () => {
    const g = chart({ kind: 'pie', values: [1, 1, 2] })
    const wedges = g.children!.filter((c) => c.shape === 'wedge')
    expect(wedges.reduce((a, w) => a + (w.arc?.[1] ?? 0), 0)).toBeCloseTo(Math.PI * 2, 5)
    expect(wedges[2]!.arc![1]).toBeCloseTo(Math.PI, 5)
  })
  it('is a bar chart by default, takes the absolute of a value, ignores non-numbers and has no chart with no value', () => {
    expect(chart({ values: [-2, 'x', 4] }).children!.filter((c) => c.shape === 'box')).toHaveLength(2)
    expect(read([{ shape: 'box' }, { shape: 'chart', values: [] }, { shape: 'chart' }, { shape: 'chart', kind: 'pie', values: [0, 0] }]).skipped).toBe(3)
  })
  it('takes at most 50 values and never more than the scene may hold, and never reads kind through the object prototype', () => {
    const g = chart({ kind: 'constructor', values: Array.from({ length: 200 }, () => 1) })
    expect(g.children!.filter((c) => c.shape === 'box')).toHaveLength(50)
    const all = read([chart({ values: Array.from({ length: 50 }, () => 1), labels: Array.from({ length: 50 }, (_, i) => `l${i}`) }), ...Array.from({ length: 150 }, () => ({ shape: 'box' }))])
    expect(flat(all.objects).length).toBeLessThanOrEqual(SCENE_MAX_OBJECTS)
  })
  it('keeps tube as a cylinder word when it comes with no points', () => {
    expect(first({ shape: 'tube', size: 2 }).shape).toBe('cylinder')
  })
  it('is never named wedge by a model: that shape is the pie\'s own', () => {
    expect(read([{ shape: 'box' }, { shape: 'wedge' }]).skipped).toBe(1)
  })
})
