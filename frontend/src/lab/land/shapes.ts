import { BufferAttribute, BufferGeometry, Color, ConeGeometry, CylinderGeometry, IcosahedronGeometry, Matrix4, SphereGeometry, Vector3 } from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'
import { randomOf } from '../city/invent'
import { noise } from '../looks/noise'
import type { LabPlant, LabPlantShapes } from '../../types/lab/land'

// What grows and lies about on the land, each one unit high and with two shapes: one of some hundred faces for near and one of a few for far. A crown is
// clusters of leaves, many small ones near and a few great ones far off. The shade within a crown is in its colours. `own` is 1 for what gets the colour of its copy (plants.ts), and 0 for bark. `leaf` is 1 for leaves,
// which move in the wind, 0 for wood, which bends with them, and RIGID for what does not move at all. `card` is where on its cluster a point of a leaf lies, or -1
// where it is none.

const RIGID = -1
/** What does not move, and is never drawn in: a house. */
export const FIXED = -2
const BARK = '#4c4033'
const white = new Color('#ffffff')

/** Without an index, with a colour for each point: by its height, from `low` at the foot to `high` at the top. */
export function painted(shape: BufferGeometry, color: string | Color, low = 1, high = 1, leafy = 0, own = color === white): BufferGeometry {
  const g = shape.index ? shape.toNonIndexed() : shape
  for (const name of Object.keys(g.attributes)) if (name !== 'position' && name !== 'normal') g.deleteAttribute(name)
  g.computeBoundingBox()
  const { min, max } = g.boundingBox!
  const at = g.attributes.position!
  const c = new Color(color)
  const [colors, leaf] = [new Float32Array(at.count * 3), new Float32Array(at.count).fill(leafy)]
  for (let i = 0; i < at.count; i++) {
    const t = low + (high - low) * ((at.getY(i) - min.y) / (max.y - min.y || 1))
    colors.set([c.r * t, c.g * t, c.b * t], i * 3)
  }
  g.setAttribute('color', new BufferAttribute(colors, 3))
  g.setAttribute('leaf', new BufferAttribute(leaf, 1))
  g.setAttribute('own', new BufferAttribute(new Float32Array(at.count).fill(own ? 1 : 0), 1))
  g.setAttribute('card', new BufferAttribute(new Float32Array(at.count * 2).fill(-1), 2))
  return g
}
/** The same attributes for points worked out one by one, all of them leaves. */
function leafy(points: number[], normals: number[], shades: number[], cards: number[]): BufferGeometry {
  const count = points.length / 3
  return new BufferGeometry()
    .setAttribute('position', new BufferAttribute(new Float32Array(points), 3))
    .setAttribute('normal', new BufferAttribute(new Float32Array(normals), 3))
    .setAttribute('color', new BufferAttribute(new Float32Array(shades.flatMap((s) => [s, s, s])), 3))
    .setAttribute('leaf', new BufferAttribute(new Float32Array(count).fill(1), 1))
    .setAttribute('own', new BufferAttribute(new Float32Array(count).fill(1), 1))
    .setAttribute('card', new BufferAttribute(new Float32Array(cards), 2))
}
interface Crown { x: number; y: number; z: number; wide: number; high: number; many: number; size: number }
/** Clusters of leaves in and on a ball: six-sided pieces, seen from both sides, that end raggedly in the shader. They are lit by the way out of the crown and not
 * by their own tilt, so that a crown is one mass in light and shade and no heap of flat pieces. */
function clusters(crowns: readonly Crown[], seed: number): BufferGeometry {
  const random = randomOf(seed)
  const [points, normals, shades, cards]: number[][] = [[], [], [], []]
  const [out, tilt, side, up, centre] = [new Vector3(), new Vector3(), new Vector3(), new Vector3(), new Vector3()]
  const SIDES = 6
  for (const crown of crowns) {
    for (let i = 0; i < crown.many; i++) {
      // Spread evenly round, most of them near the outside.
      const [y, turn] = [1 - (2 * (i + 0.5)) / crown.many, i * 2.39996 + random() * 0.6]
      const r = Math.sqrt(1 - y * y)
      out.set(Math.cos(turn) * r, y, Math.sin(turn) * r)
      const deep = 0.6 + 0.45 * random()
      centre.set(crown.x + out.x * crown.wide * deep, crown.y + out.y * crown.high * deep, crown.z + out.z * crown.wide * deep)
      tilt.copy(out).add(up.set(random() - 0.5, random() - 0.5, random() - 0.5).multiplyScalar(1.4)).normalize()
      side.set(0, 1, 0).cross(tilt).normalize()
      if (!side.lengthSq()) side.set(1, 0, 0)
      up.copy(tilt).cross(side)
      const size = crown.size * (0.75 + 0.5 * random())
      // Each cluster is torn its own way: which way is said in the whole twos before where a point lies on it.
      const own = 2 * Math.floor(random() * 16)
      const lit = 0.5 + 0.55 * Math.max(0, Math.min(1, (out.y + 1) / 2)) + 0.14 * (random() - 0.5)
      const corner = (k: number) => {
        const a = (k / SIDES) * Math.PI * 2
        return { p: centre.clone().addScaledVector(side, Math.cos(a) * size).addScaledVector(up, Math.sin(a) * size), u: 0.5 + 0.5 * Math.cos(a), v: 0.5 + 0.5 * Math.sin(a) }
      }
      const middle = { p: centre.clone(), u: 0.5, v: 0.5 }
      out.y = out.y * 0.8 + 0.45
      out.normalize()
      for (let k = 0; k < SIDES; k++) {
        const [a, b] = [corner(k), corner(k + 1)]
        for (const v of [middle, a, b, middle, b, a]) {
          points.push(v.p.x, v.p.y, v.p.z)
          normals.push(out.x, out.y, out.z)
          shades.push(lit)
          cards.push(own + v.u, v.v)
        }
      }
    }
  }
  return leafy(points, normals, shades, cards)
}
/** A ball that is no ball: pushed in and out by noise, and smooth as a crown is or with faces as a stone has. */
function lump(detail: number, uneven: number, seed: number, faces = false): BufferGeometry {
  const g = new IcosahedronGeometry(1, detail)
  const at = g.attributes.position!
  const p = new Vector3()
  for (let i = 0; i < at.count; i++) {
    p.fromBufferAttribute(at, i)
    const k = 1 + uneven * noise(p.x * 1.7 + seed, p.y * 1.7, p.z * 1.7, 3)
    at.setXYZ(i, p.x * k, p.y * k, p.z * k)
  }
  if (faces) { g.computeVertexNormals(); return g }
  const normal = g.attributes.normal!
  for (let i = 0; i < at.count; i++) { p.fromBufferAttribute(at, i).normalize(); normal.setXYZ(i, p.x, p.y, p.z) }
  return g
}
const put = (g: BufferGeometry, x: number, y: number, z: number, sx: number, sy = sx, sz = sx) => g.applyMatrix4(new Matrix4().makeScale(sx, sy, sz).setPosition(x, y, z))
const trunk = (high: number, top: number, foot: number, sides: number) => painted(new CylinderGeometry(top, foot, high, sides, 1, true).translate(0, high / 2, 0), BARK, 0.7, 1.1)
const joined = (...parts: BufferGeometry[]) => mergeGeometries(parts)

function broadleaf(): LabPlantShapes {
  const lump1 = (detail: number, x: number, y: number, z: number, wide: number, high: number, seed: number, low = 0.42, top = 1.12) => painted(put(lump(detail, 0.42, seed), x, y, z, wide, high, wide), white, low, top, 1)
  const bough = (turn: number, from: number, long: number) => painted(new CylinderGeometry(0.006, 0.014, long, 4, 1, true).translate(0, long / 2, 0).rotateZ(-0.75).rotateY(turn).translate(0, from, 0), BARK, 0.8, 1.05)
  const crowns: Crown[] = [
    { x: 0, y: 0.7, z: 0, wide: 0.25, high: 0.26, many: 26, size: 0.11 },
    { x: 0.19, y: 0.56, z: 0.08, wide: 0.15, high: 0.13, many: 8, size: 0.102 },
    { x: -0.17, y: 0.58, z: -0.12, wide: 0.16, high: 0.14, many: 8, size: 0.102 },
    { x: -0.03, y: 0.52, z: 0.19, wide: 0.13, high: 0.11, many: 6, size: 0.095 },
    // Leaves deep inside, so the heart is not seen bare from under the crown.
    { x: 0, y: 0.67, z: 0, wide: 0.13, high: 0.13, many: 8, size: 0.11 },
  ]
  return {
    // A dark heart keeps a crown from being seen through.
    near: joined(trunk(0.5, 0.022, 0.044, 6), bough(0.4, 0.34, 0.24), bough(2.5, 0.38, 0.22), bough(4.4, 0.3, 0.22), lump1(1, 0, 0.67, 0, 0.11, 0.11, 1, 0.3, 0.5), clusters(crowns, 5)),
    // Far off a few great clusters round a small heart: the edge of a crown stays broken, and it is no smooth ball.
    far: joined(trunk(0.4, 0.03, 0.045, 3), lump1(0, 0, 0.65, 0, 0.13, 0.13, 1, 0.4, 0.8), clusters([{ x: 0, y: 0.65, z: 0, wide: 0.24, high: 0.24, many: 6, size: 0.19 }], 3)),
  }
}
/** Boughs that droop all round a stem, in tiers that lie over each other, the widest at the foot. */
function boughs(tiers: number, far = false): BufferGeometry {
  const random = randomOf(11)
  const [points, normals, shades, cards]: number[][] = [[], [], [], []]
  for (let i = 0; i < tiers; i++) {
    const up = i / (tiers - 1)
    const [y, reach] = [0.17 + 0.74 * up, 0.29 * (1 - up * 0.86)]
    const many = far ? (up > 0.75 ? 4 : 6) : up > 0.75 ? 5 : 8
    // As tall as the step to the next tier: the few tiers of a far tree left its top hanging in the air.
    const tall = 0.85 / (tiers - 1)
    for (let k = 0; k < many; k++) {
      const turn = (k / many) * Math.PI * 2 + i * 0.7 + random() * 0.35
      const [c, s, long] = [Math.cos(turn), Math.sin(turn), reach * (0.8 + 0.4 * random())]
      const at = (out: number, side: number, rise: number) => new Vector3(c * out - s * side, y + rise, s * out + c * side)
      const [foot, left, tip, right] = [at(0, 0, Math.min(tall, 1 - y)), at(long * 0.55, long * 0.34, 0), at(long, 0, -long * 0.22), at(long * 0.55, -long * 0.34, 0)]
      const lit = [0.45 + 0.35 * up, 0.62 + 0.4 * up, 0.8 + 0.42 * up]
      // Seen from above, and near by from below as well: far off the core behind is enough.
      const faces = [[foot, 0], [left, 1], [tip, 2], [foot, 0], [tip, 2], [right, 1], [foot, 0], [tip, 2], [left, 1], [foot, 0], [right, 1], [tip, 2]] as const
      for (const [v, shade] of far ? faces.slice(0, 6) : faces) {
        points.push(v.x, v.y, v.z)
        const n = new Vector3(c, 0.85, s).normalize()
        normals.push(n.x, n.y, n.z)
        shades.push(lit[shade]!)
        cards.push(-1, -1)
      }
    }
  }
  return leafy(points, normals, shades, cards)
}
function conifer(): LabPlantShapes {
  const tier = (sides: number, y: number, wide: number, high: number, low = 0.4, top = 1.1) => {
    const g = new ConeGeometry(wide, high, sides, 1, true)
    const at = g.attributes.position!
    // The boughs hang at their ends, one lower than the next.
    for (let i = 0; i < at.count; i++) if (at.getY(i) < 0) { const k = i % 2 ? 1.12 : 0.86; at.setXYZ(i, at.getX(i) * k, at.getY(i) - (i % 2 ? 0.035 : 0), at.getZ(i) * k) }
    g.computeVertexNormals()
    return painted(g.translate(0, y + high / 2, 0), white, low, top, 1)
  }
  return {
    near: joined(trunk(0.3, 0.02, 0.035, 5), tier(7, 0.14, 0.12, 0.72, 0.3, 0.55), boughs(10), tier(5, 0.86, 0.035, 0.14, 0.9, 1.15)),
    far: joined(tier(5, 0.1, 0.13, 0.8, 0.4, 0.8), boughs(4, true)),
  }
}
function palm(): LabPlantShapes {
  const lean = (y: number) => 0.12 * y * y
  const stem = (sides: number, parts: number) => {
    const g = new CylinderGeometry(0.016, 0.03, 0.86, sides, parts, true).translate(0, 0.43, 0)
    const at = g.attributes.position!
    for (let i = 0; i < at.count; i++) at.setX(i, at.getX(i) + lean(at.getY(i)))
    return painted(g, '#83694a', 0.75, 1.1)
  }
  const fronds = (many: number, parts: number) => Array.from({ length: many }, (_v, k) => {
    const turn = (k / many) * Math.PI * 2 + (k % 2) * 0.2
    const [long, lift] = [0.36 + 0.05 * (k % 3), 0.16 - 0.1 * (k % 2)]
    const spine = (t: number) => new Vector3(Math.cos(turn) * long * t, lift * t - 0.42 * t * t * t, Math.sin(turn) * long * t)
    const side = new Vector3(-Math.sin(turn), 0, Math.cos(turn))
    const points: number[] = []
    for (let i = 0; i < parts; i++) for (const s of [1, -1]) {
      const [a, b] = [i / parts, (i + 1) / parts]
      const wide = (t: number) => 0.055 * Math.sin(Math.min(1, t * 1.15 + 0.12) * Math.PI)
      const [p, q] = [spine(a), spine(b)]
      const out = (at: Vector3, t: number) => at.clone().addScaledVector(side, s * wide(t)).setY(at.y - wide(t) * 0.7)
      const [r, u] = [out(p, a), out(q, b)]
      for (const v of s > 0 ? [p, r, q, q, r, u] : [p, q, r, q, u, r]) points.push(v.x + lean(0.86), v.y + 0.86, v.z)
    }
    const g = new BufferGeometry().setAttribute('position', new BufferAttribute(new Float32Array(points), 3))
    g.computeVertexNormals()
    return painted(g, white, 0.62, 1.15, 0.4)
  })
  return { near: joined(stem(6, 5), ...fronds(11, 5)), far: joined(stem(3, 1), ...fronds(7, 2)) }
}
function acacia(): LabPlantShapes {
  const flat = (detail: number, x: number, y: number, z: number, wide: number, seed: number) => painted(put(lump(detail, 0.4, seed), x, y, z, wide, 0.1, wide), white, 0.45, 1.12, 1)
  const crown = (x: number, y: number, z: number, wide: number, many: number): Crown => ({ x, y, z, wide, high: 0.07, many, size: 0.09 })
  return {
    near: joined(trunk(0.8, 0.018, 0.035, 6), flat(1, 0, 0.83, 0, 0.26, 2), clusters([crown(0, 0.85, 0, 0.4, 44), crown(0.27, 0.77, 0.1, 0.21, 14), crown(-0.26, 0.8, -0.12, 0.23, 16)], 9)),
    far: joined(trunk(0.78, 0.02, 0.035, 3), flat(1, 0, 0.82, 0, 0.46, 2)),
  }
}
/** A stem of a cactus: ribs all along it, and a round top. */
function stem(sides: number, high: number, wide: number, ribs: boolean): BufferGeometry {
  const body = new CylinderGeometry(wide * 0.92, wide, high, sides, 1, true).translate(0, high / 2, 0)
  const cap = new SphereGeometry(wide * 0.92, sides, ribs ? 3 : 2, 0, Math.PI * 2, 0, Math.PI / 2).translate(0, high, 0)
  if (ribs) for (const g of [body, cap]) {
    const at = g.attributes.position!
    for (let i = 0; i < at.count; i++) {
      const rib = Math.round((Math.atan2(at.getZ(i), at.getX(i)) / (Math.PI * 2)) * sides)
      if (rib % 2) at.setXYZ(i, at.getX(i) * 0.82, at.getY(i), at.getZ(i) * 0.82)
    }
    g.computeVertexNormals()
  }
  return mergeGeometries([body.toNonIndexed(), cap.toNonIndexed()])
}
function cactus(): LabPlantShapes {
  const all = (sides: number, ribs: boolean) => {
    const green = (g: BufferGeometry, low = 0.7) => painted(g, white, low, 1.1, RIGID)
    const upright = (x: number, from: number, high: number, wide: number) => green(stem(sides, high, wide, ribs).translate(x, from, 0), 0.75)
    const elbow = (x: number, y: number, long: number, wide: number) => green(new CylinderGeometry(wide, wide, long, sides).rotateZ(Math.PI / 2).translate(x, y, 0), 0.85)
    return joined(upright(0, 0, 0.93, 0.078), elbow(0.1, 0.44, 0.19, 0.045), upright(0.19, 0.42, 0.3, 0.05), elbow(-0.09, 0.34, 0.17, 0.045), upright(-0.17, 0.32, 0.36, 0.05))
  }
  return { near: all(14, true), far: all(5, false) }
}
function dead(): LabPlantShapes {
  const branch = (turn: number, from: number, long: number) => painted(new CylinderGeometry(0.004, 0.016, long, 4, 1, true).translate(0, long / 2, 0).rotateZ(-0.85).rotateY(turn).translate(0, from, 0), '#6d6154', 0.85, 1.1)
  const stem = (sides: number) => painted(new CylinderGeometry(0.008, 0.035, 1, sides, 1, true).translate(0, 0.5, 0), '#6d6154', 0.7, 1.1)
  return { near: joined(stem(6), ...[0, 1, 2, 3, 4, 5, 6].map((k) => branch(k * 2.4, 0.35 + k * 0.08, 0.4 - k * 0.035))), far: joined(stem(3), ...[0, 1, 2].map((k) => branch(k * 2.1, 0.45 + k * 0.15, 0.32))) }
}
const rock = (): LabPlantShapes => {
  const stone = (detail: number) => painted(put(lump(detail, 0.7, 3, true), 0, 0.32, 0, 0.62, 0.62, 0.5), white, 0.62, 1.1, RIGID)
  return { near: stone(2), far: stone(0) }
}
function tuft(): LabPlantShapes {
  const blades = (many: number) => {
    const points: number[] = []
    for (let k = 0; k < many; k++) {
      const [turn, off] = [k * 2.4, 0.07 * Math.sqrt(k)]
      const [c, s, high] = [Math.cos(turn), Math.sin(turn), 0.65 + 0.35 * ((k * 0.618) % 1)]
      points.push(c * off - s * 0.05, 0, s * off + c * 0.05, c * off + s * 0.05, 0, s * off - c * 0.05, c * (off + 0.32), high, s * (off + 0.32))
    }
    const g = new BufferGeometry().setAttribute('position', new BufferAttribute(new Float32Array(points), 3))
    // Lit as the ground under it, or a meadow would flicker with bright and dark blades.
    g.setAttribute('normal', new BufferAttribute(new Float32Array(points.length).map((_v, i) => (i % 3 === 1 ? 1 : 0)), 3))
    return painted(g, white, 0.55, 1.2)
  }
  return { near: blades(11), far: blades(4) }
}

const MAKE: Record<LabPlant, () => LabPlantShapes> = { broadleaf, conifer, palm, acacia, cactus, dead, rock, tuft }
export const shapesOf = (kind: LabPlant) => MAKE[kind]()
