import { BoxGeometry, BufferAttribute, type BufferGeometry, Color, ConeGeometry, CylinderGeometry, IcosahedronGeometry, Matrix4, Vector3 } from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'
import type { LabBeing } from '../../types/lab/life'

// The bodies of people and animals (ADR-0196), in metres, facing along x, some hundred faces each. Three plans are enough: one that walks upright, one on four
// legs with proportions of its own, and one with wings. Each point knows the joint it turns about, so the picture card moves the limbs (herd.ts).

/** Whose colour a point has: its own, that of the copy (a coat, a fur), or one of those the shader picks for each person. */
const PART = { own: 0, main: 1, legs: 2, skin: 3, hair: 4 } as const
/** The joint a limb turns about, how far it swings, where in the step it begins, and how far it goes down as the head is lowered. */
interface Joint { x: number; y: number; swing?: number; from?: number; bows?: number; flaps?: number; knee?: Knee }
/** The second joint of a limb: how far what is below it folds while it is carried forward, and how far it is bent all the while; above 0 is forward. */
interface Knee { x: number; y: number; folds?: number; keeps?: number }
type Point = readonly [number, number, number]

function limb(shape: BufferGeometry, color: string, part: number, joint: Joint = { x: 0, y: 0 }, shade: readonly [number, number] = [1, 1]): BufferGeometry {
  const g = shape.index ? shape.toNonIndexed() : shape
  g.deleteAttribute('uv')
  g.computeBoundingBox()
  const { min, max } = g.boundingBox!
  const [at, c] = [g.attributes.position!, new Color(color)]
  const [colors, joints, moves, knees] = [new Float32Array(at.count * 4), new Float32Array(at.count * 4), new Float32Array(at.count * 2), new Float32Array(at.count * 4)]
  const { knee } = joint
  for (let i = 0; i < at.count; i++) {
    const t = shade[0] + (shade[1] - shade[0]) * ((at.getY(i) - min.y) / (max.y - min.y || 1))
    colors.set([c.r * t, c.g * t, c.b * t, part], i * 4)
    joints.set([joint.x, joint.y, joint.swing ?? 0, joint.from ?? 0], i * 4)
    moves.set([joint.bows ?? 0, joint.flaps ?? 0], i * 2)
    if (knee) knees.set([knee.x, knee.y, knee.folds ?? 0, knee.keeps ?? 0], i * 4)
  }
  g.setAttribute('paint', new BufferAttribute(colors, 4))
  g.setAttribute('joint', new BufferAttribute(joints, 4))
  g.setAttribute('moves', new BufferAttribute(moves, 2))
  g.setAttribute('knee', new BufferAttribute(knees, 4))
  return g
}
const ball = (at: Point, size: Point, detail = 1) => new IcosahedronGeometry(1, detail).applyMatrix4(new Matrix4().makeScale(...size).setPosition(...at))
/** A tapered rod from one place to another. */
function rod(a: Point, b: Point, thick: number, thin: number, sides = 6): BufferGeometry {
  const [from, to] = [new Vector3(...a), new Vector3(...b)]
  const way = to.clone().sub(from)
  const g = new CylinderGeometry(thin, thick, way.length(), sides, 1)
  const turn = new Matrix4().makeBasis(...basis(way.normalize()))
  return g.applyMatrix4(turn.setPosition(from.add(to).multiplyScalar(0.5)))
}
function basis(up: Vector3): [Vector3, Vector3, Vector3] {
  const side = Math.abs(up.y) > 0.9 ? new Vector3(1, 0, 0) : new Vector3(0, 1, 0)
  const x = new Vector3().crossVectors(up, side).normalize()
  return [x, up, new Vector3().crossVectors(x, up)]
}
const white = '#ffffff'

function person(): BufferGeometry {
  const parts = [
    limb(new CylinderGeometry(0.205, 0.165, 0.56, 8).scale(0.6, 1, 1).translate(0, 1.16, 0), white, PART.main, undefined, [0.78, 1.05]),
    limb(ball([0, 1.42, 0], [0.12, 0.09, 0.2]), white, PART.main),
    limb(ball([0, 0.9, 0], [0.125, 0.11, 0.17]), white, PART.legs, undefined, [0.8, 1]),
    limb(rod([0, 1.42, 0], [0.01, 1.54, 0], 0.055, 0.05, 5), white, PART.skin, undefined, [0.75, 0.75]),
    limb(ball([0.015, 1.62, 0], [0.098, 0.125, 0.082]), white, PART.skin, undefined, [0.85, 1.05]),
    limb(ball([-0.022, 1.665, 0], [0.105, 0.1, 0.094]), white, PART.hair, undefined, [0.7, 1.1]),
  ]
  for (const side of [-1, 1]) {
    const hip = { x: 0, y: 0.92, swing: 0.4, from: side > 0 ? 0 : Math.PI }
    const arm = { x: 0, y: 1.41, swing: 0.42, from: side > 0 ? Math.PI : 0 }
    const shin = { ...hip, knee: { x: 0, y: 0.5, folds: -0.9 } }
    const hand = { ...arm, knee: { x: -0.01, y: 1.13, keeps: 0.4 } }
    parts.push(
      limb(rod([0, 0.94, side * 0.085], [0, 0.5, side * 0.09], 0.088, 0.062), white, PART.legs, hip, [0.75, 1]),
      limb(rod([0, 0.5, side * 0.09], [-0.02, 0.06, side * 0.09], 0.062, 0.045), white, PART.legs, shin, [0.7, 0.8]),
      limb(new BoxGeometry(0.25, 0.08, 0.09).translate(0.05, 0.04, side * 0.09), '#1f1c1a', PART.own, shin),
      limb(rod([0, 1.42, side * 0.205], [-0.01, 1.13, side * 0.245], 0.056, 0.045, 5), white, PART.main, arm, [0.8, 1]),
      limb(rod([-0.01, 1.13, side * 0.245], [0.05, 0.87, side * 0.24], 0.043, 0.034, 5), white, PART.main, hand, [0.75, 0.85]),
      limb(ball([0.06, 0.83, side * 0.24], [0.04, 0.055, 0.03], 0), white, PART.skin, hand),
      // What closes the bend of a knee.
      limb(ball([0, 0.5, side * 0.09], [0.06, 0.06, 0.06], 0), white, PART.legs, hip, [0.75, 0.8]),
    )
  }
  return mergeGeometries(parts)
}

/** An animal on four legs, in metres: how high its back is, how long, how wide and how deep its body, and its neck, head, legs and tail. */
interface Beast { back: number; long: number; wide: number; deep: number; neck: number; rises: number; head: number; leg: number; tail: number; ears?: number; horns?: 'short' | 'antlers' | 'knobs'; trunk?: boolean; mane?: string; legs?: string; face?: string; wool?: boolean; hump?: boolean }
const BEASTS: Record<Exclude<LabBeing, 'person' | 'bird'>, Beast> = {
  cow: { back: 1.42, long: 1.55, wide: 0.36, deep: 0.4, neck: 0.55, rises: 0.25, head: 0.25, leg: 0.075, tail: 0.75, ears: 0.12, horns: 'short', face: '#e2d9cc' },
  horse: { back: 1.58, long: 1.5, wide: 0.27, deep: 0.33, neck: 0.85, rises: 0.95, head: 0.26, leg: 0.065, tail: 0.8, ears: 0.09, mane: '#2a201a' },
  sheep: { back: 0.82, long: 0.85, wide: 0.27, deep: 0.29, neck: 0.25, rises: 0.6, head: 0.14, leg: 0.035, tail: 0.12, ears: 0.09, legs: '#3a332d', face: '#3a332d', wool: true },
  deer: { back: 1.12, long: 1.05, wide: 0.18, deep: 0.23, neck: 0.6, rises: 1.1, head: 0.16, leg: 0.036, tail: 0.13, ears: 0.12, horns: 'antlers' },
  dog: { back: 0.56, long: 0.6, wide: 0.1, deep: 0.13, neck: 0.2, rises: 0.9, head: 0.12, leg: 0.03, tail: 0.3, ears: 0.06 },
  elephant: { back: 3, long: 2.9, wide: 0.82, deep: 0.92, neck: 0.55, rises: 0.35, head: 0.56, leg: 0.24, tail: 0.95, ears: 0.75, trunk: true },
  giraffe: { back: 2.95, long: 1.7, wide: 0.36, deep: 0.48, neck: 2.3, rises: 1.18, head: 0.3, leg: 0.1, tail: 0.9, ears: 0.13, horns: 'knobs' },
  camel: { back: 1.75, long: 1.6, wide: 0.33, deep: 0.4, neck: 1.05, rises: 0.75, head: 0.24, leg: 0.075, tail: 0.5, ears: 0.07, hump: true },
}
function beast(b: Beast): BufferGeometry {
  const middle = b.back - b.deep
  const half = b.long / 2
  const body = (at: Point, size: Point, detail = 2) => {
    const g = ball(at, size, detail)
    const p = g.attributes.position!
    // Wool stands out in lumps.
    if (b.wool) { for (let i = 0; i < p.count; i++) { const k = 1 + 0.09 * Math.sin(p.getX(i) * 31) * Math.sin(p.getY(i) * 37) * Math.sin(p.getZ(i) * 33 + 1); p.setXYZ(i, p.getX(i) * k, middle + (p.getY(i) - middle) * k, p.getZ(i) * k) } }
    return limb(g, white, PART.main, undefined, [0.55, 1.08])
  }
  const parts = [
    body([0, middle, 0], [half * 1.08, b.deep * 0.96, b.wide]),
    body([half * 0.6, middle + b.deep * 0.08, 0], [half * 0.46, b.deep, b.wide * 0.96], 1),
    body([-half * 0.62, middle + b.deep * 0.1, 0], [half * 0.44, b.deep * 0.96, b.wide * 1.02], 1),
  ]
  // Low and long, sunk into the back: a ball on top read as a load tied there.
  if (b.hump) parts.push(body([-0.05, b.back - 0.04, 0], [0.52, 0.34, 0.25], 2))
  for (const x of [1, -1]) for (const z of [1, -1]) {
    // A walk has four beats: each hind foot, then the fore foot of the same side.
    const hip = { x: x * half * 0.72, y: middle, swing: 0.36, from: (z > 0 ? 0 : Math.PI) + (x > 0 ? Math.PI / 2 : 0) }
    const [knee, foot] = [middle * 0.5, b.leg * 0.4]
    // A fore leg folds back at its knee, a hind one forward at its hock.
    const low = { ...hip, knee: { x: x * half * 0.72 + (x < 0 ? -b.leg * 0.8 : 0), y: knee, folds: x > 0 ? -0.8 : 0.5 } }
    const at = (y: number, bent = 0): Point => [x * half * 0.72 + bent, y, z * b.wide * 0.62]
    parts.push(
      // The shoulder or the haunch: with a leg alone its flat top stood out of the side.
      limb(ball(at(middle), [b.leg * 2, b.leg * 1.6, b.leg * 2]), b.legs ?? white, b.legs ? PART.own : PART.main, hip, [0.8, 0.95]),
      limb(rod(at(middle), at(knee, x < 0 ? -b.leg * 0.8 : 0), b.leg * 2, b.leg * 1.05), b.legs ?? white, b.legs ? PART.own : PART.main, hip, [0.62, 0.85]),
      limb(rod(at(knee, x < 0 ? -b.leg * 0.8 : 0), at(foot), b.leg * 1.05, b.leg * 0.75), b.legs ?? white, b.legs ? PART.own : PART.main, low, [0.5, 0.62]),
      limb(new CylinderGeometry(b.leg, b.leg * 1.25, foot * 2, 6).translate(at(0)[0], foot, at(0)[2]), '#28211c', PART.own, low),
      limb(ball(at(knee, x < 0 ? -b.leg * 0.8 : 0), [b.leg * 1.02, b.leg * 1.02, b.leg * 1.02], 0), b.legs ?? white, b.legs ? PART.own : PART.main, hip, [0.6, 0.64]),
    )
  }
  const root: Point = [half * 0.82, middle + b.deep * 0.4, 0]
  const top: Point = [root[0] + Math.cos(b.rises) * b.neck, root[1] + Math.sin(b.rises) * b.neck, 0]
  // As far down as brings the mouth to the grass, but not through the ground.
  const nod = { x: root[0], y: root[1], bows: b.trunk ? -0.12 : -Math.min(2.1, b.rises + Math.asin(Math.min(0.95, (root[1] - b.head * 0.7) / (b.neck + b.head * 1.6)))) }
  const h = b.head
  const face = b.face ?? white
  const facePart = b.face ? PART.own : PART.main
  parts.push(
    limb(rod(root, top, b.deep * 0.62, h * 0.55, 7), white, PART.main, nod, [0.75, 1]),
    limb(ball([top[0] + h * 0.25, top[1] + h * 0.1, 0], [h * 0.75, h * 0.62, h * 0.5]), white, PART.main, nod, [0.75, 1.05]),
    limb(rod([top[0] + h * 0.5, top[1], 0], [top[0] + h * 1.65, top[1] - h * 0.55, 0], h * 0.46, h * 0.3, 6), face, facePart, nod, [0.7, 0.95]),
    limb(rod([-half * 1.02, middle + b.deep * 0.5, 0], [-half * 1.14, middle + b.deep * 0.5 - b.tail, 0], b.leg * 0.6, b.leg * 0.35, 4), b.mane ?? white, b.mane ? PART.own : PART.main, { x: -half, y: middle + b.deep * 0.5, swing: 0.12 }, [0.6, 0.9]),
  )
  const ear = b.ears ?? 0
  for (const z of [1, -1]) {
    parts.push(limb(b.trunk ? ball([top[0] - h * 0.1, top[1] - h * 0.1, z * h * 0.95], [ear * 0.55, ear * 0.75, 0.05]) : new ConeGeometry(ear * 0.42, ear * 1.5, 4).rotateX(z * 0.9).translate(top[0] + h * 0.05, top[1] + h * 0.68, z * h * 0.5), white, PART.main, nod, [0.62, 0.8]))
    if (b.horns === 'short') parts.push(limb(rod([top[0] + h * 0.1, top[1] + h * 0.55, z * h * 0.35], [top[0] + h * 0.3, top[1] + h * 1.1, z * h * 0.95], 0.03, 0.008, 4), '#d8ccb0', PART.own, nod))
    if (b.horns === 'knobs') parts.push(limb(rod([top[0] + h * 0.1, top[1] + h * 0.5, z * h * 0.25], [top[0], top[1] + h * 1.1, z * h * 0.28], 0.03, 0.035, 4), '#3a2a1c', PART.own, nod))
    if (b.horns === 'antlers') for (const [x, y, w, u, v, q] of [[0, 0.5, 0.25, -0.6, 2.2, 1.2], [-0.35, 1.5, 0.85, 0.5, 2.3, 1.2], [-0.15, 1, 0.55, 0.6, 1.6, 0.8]] as const) parts.push(limb(rod([top[0] + x * h, top[1] + y * h, z * w * h], [top[0] + u * h, top[1] + v * h, z * q * h], 0.016, 0.007, 3), '#8d7455', PART.own, nod))
    if (b.trunk) parts.push(limb(rod([top[0] + h * 0.8, top[1] - h * 0.6, z * h * 0.35], [top[0] + h * 1.9, top[1] - h * 0.95, z * h * 0.45], 0.06, 0.015, 5), '#eee4d0', PART.own, nod))
  }
  if (b.trunk) parts.push(limb(rod([top[0] + h * 1.4, top[1] - h * 0.4, 0], [top[0] + h * 1.75, 0.35, 0], h * 0.3, h * 0.13, 6), white, PART.main, nod, [0.7, 0.9]))
  if (b.mane) parts.push(limb(rod([root[0] - b.deep * 0.35, root[1] + b.deep * 0.35, 0], [top[0] - h * 0.3, top[1] + h * 0.5, 0], 0.06, 0.05, 4), b.mane, PART.own, nod))
  return mergeGeometries(parts)
}

function bird(): BufferGeometry {
  const parts = [
    limb(ball([0, 0, 0], [0.24, 0.075, 0.08]), white, PART.main, undefined, [0.8, 1]),
    limb(ball([0.24, 0.035, 0], [0.075, 0.06, 0.055], 0), white, PART.main),
    limb(new ConeGeometry(0.02, 0.09, 4).rotateZ(-Math.PI / 2).translate(0.35, 0.03, 0), '#c98a2b', PART.own),
    limb(new ConeGeometry(0.08, 0.2, 4).rotateZ(-Math.PI / 2).scale(1, 0.25, 1).translate(-0.28, 0.01, 0), white, PART.main, undefined, [0.7, 0.8]),
  ]
  for (const z of [1, -1]) {
    // A wing is flat, and goes up and down about where it leaves the body.
    const wing = new BoxGeometry(0.2, 0.014, 0.62, 1, 1, 3).translate(0, 0.02, z * 0.36)
    const p = wing.attributes.position!
    for (let i = 0; i < p.count; i++) { const out = Math.abs(p.getZ(i)) / 0.67; p.setX(i, p.getX(i) * (1 - 0.72 * out) - 0.13 * out * out) }
    wing.computeVertexNormals()
    parts.push(limb(wing, white, PART.main, { x: 0, y: 0.02, flaps: z }, [0.85, 1]))
  }
  return mergeGeometries(parts)
}

export const BEINGS = ['person', 'bird', ...Object.keys(BEASTS)] as LabBeing[]
export const isBeing = (v: unknown): v is LabBeing => BEINGS.includes(v as LabBeing)
export function bodyOf(kind: LabBeing): BufferGeometry {
  if (kind === 'person') return person()
  return kind === 'bird' ? bird() : beast(BEASTS[kind])
}
/** How high the hips of each are, how far its legs swing, and how far fore and hind ones stand apart, in metres; one on two legs has them in one place. */
export function hipsOf(kind: LabBeing): { high: number; swing: number; apart: number } {
  if (kind === 'person') return { high: 0.92, swing: 0.4, apart: 0 }
  return kind === 'bird' ? { high: 0, swing: 0, apart: 0 } : { high: BEASTS[kind].back - BEASTS[kind].deep, swing: 0.36, apart: BEASTS[kind].long * 0.72 }
}
/** How fast each walks and runs, in metres a second, and how long its step is, in metres. */
export const GAIT: Record<LabBeing, { walks: number; runs: number; step: number }> = {
  person: { walks: 1.3, runs: 4.6, step: 1.45 }, bird: { walks: 9, runs: 15, step: 5 }, cow: { walks: 0.7, runs: 6, step: 1.5 }, horse: { walks: 1.5, runs: 12, step: 2 }, sheep: { walks: 0.6, runs: 5, step: 0.8 }, deer: { walks: 1.1, runs: 12, step: 1.3 },
  dog: { walks: 1.4, runs: 8, step: 0.7 }, elephant: { walks: 1.4, runs: 6, step: 3 }, giraffe: { walks: 1.4, runs: 12, step: 3.4 }, camel: { walks: 1.3, runs: 9, step: 2 },
}
/** The colours of their coats, and for the first ones how much of it is spotted with the second colour of the shader. */
export const COATS: Record<LabBeing, { colors: readonly string[]; spots: number; spot: string }> = {
  person: { colors: ['#2f3e55', '#7b2f2c', '#d9d5cb', '#3f5a45', '#23252a', '#a08258', '#6a7f98', '#8d8f93', '#c28a3c', '#5d3b52', '#e4e1da', '#4c4038'], spots: 0, spot: white },
  bird: { colors: ['#e9ebec', '#dfe3e6', '#cfd3d6'], spots: 0, spot: white },
  cow: { colors: ['#e8e0d3', '#8a4f2f', '#6d3d25', '#eae4d8'], spots: 0.5, spot: '#2a211c' }, horse: { colors: ['#6b3f25', '#4a2c1c', '#8a5c37', '#2c2521', '#b9a58c'], spots: 0, spot: white },
  sheep: { colors: ['#e6dfcf', '#dcd3c0', '#efe9dc'], spots: 0, spot: white }, deer: { colors: ['#8a5f3b', '#7a5231', '#96693f'], spots: 0, spot: white }, dog: { colors: ['#a9763f', '#2b2522', '#d9cbb3', '#5c3d27'], spots: 0, spot: white },
  elephant: { colors: ['#77726d', '#6b6762'], spots: 0, spot: white }, giraffe: { colors: ['#dcc08c', '#d3b47c'], spots: 0.62, spot: '#7a4a25' }, camel: { colors: ['#b98f5c', '#a87e4d', '#c7a274'], spots: 0, spot: white },
}
