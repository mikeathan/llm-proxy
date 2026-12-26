import { BufferAttribute, BufferGeometry, Color, ConeGeometry, CylinderGeometry, IcosahedronGeometry, Matrix4, Vector3 } from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'
import { noise } from '../noise'
import type { LabPlant, LabPlantShapes } from '../../types/labLand'

// What grows and lies about on the land, each one unit high and with two shapes: one of some hundred faces for near and one of a few for far. The shade within a
// crown is in its colours. `own` is 1 for what gets the colour of its copy (plants.ts), and 0 for bark. `leaf` is 1 for leaves,
// which are ragged and move in the wind, 0 for wood, which bends with them, and RIGID for what does not move at all.

const RIGID = -1
/** What does not move, and is never drawn in: a house. */
export const FIXED = -2
const BARK = '#5b4630'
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
  return g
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
  const crown = (detail: number, x: number, y: number, z: number, wide: number, high: number, seed: number) => painted(put(lump(detail, 0.42, seed), x, y, z, wide, high, wide), white, 0.42, 1.12, 1)
  return {
    near: joined(trunk(0.45, 0.022, 0.042, 6), crown(3, 0, 0.68, 0, 0.29, 0.29, 1), crown(2, 0.19, 0.55, 0.08, 0.2, 0.17, 4), crown(2, -0.16, 0.57, -0.12, 0.21, 0.18, 7), crown(1, -0.02, 0.5, 0.2, 0.17, 0.14, 9)),
    far: joined(trunk(0.4, 0.03, 0.045, 3), crown(1, 0, 0.65, 0, 0.35, 0.34, 1)),
  }
}
function conifer(): LabPlantShapes {
  const tier = (sides: number, y: number, wide: number, high: number) => {
    const g = new ConeGeometry(wide, high, sides, 1, true)
    const at = g.attributes.position!
    // The boughs hang at their ends, one lower than the next.
    for (let i = 0; i < at.count; i++) if (at.getY(i) < 0) { const k = i % 2 ? 1.12 : 0.86; at.setXYZ(i, at.getX(i) * k, at.getY(i) - (i % 2 ? 0.035 : 0), at.getZ(i) * k) }
    g.computeVertexNormals()
    return painted(g.translate(0, y + high / 2, 0), white, 0.4, 1.1, 1)
  }
  return {
    near: joined(trunk(0.2, 0.025, 0.035, 5), tier(12, 0.1, 0.25, 0.34), tier(12, 0.28, 0.205, 0.31), tier(10, 0.46, 0.155, 0.28), tier(8, 0.63, 0.105, 0.24), tier(6, 0.78, 0.058, 0.22)),
    far: joined(tier(6, 0.08, 0.24, 0.5), tier(5, 0.45, 0.15, 0.55)),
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
  return { near: joined(trunk(0.8, 0.018, 0.035, 6), flat(3, 0, 0.84, 0, 0.42, 2), flat(2, 0.26, 0.76, 0.1, 0.24, 5), flat(2, -0.25, 0.79, -0.12, 0.26, 8)), far: joined(trunk(0.78, 0.02, 0.035, 3), flat(1, 0, 0.82, 0, 0.46, 2)) }
}
function cactus(): LabPlantShapes {
  const arm = (sides: number, x: number, from: number, high: number, wide: number) => painted(new CylinderGeometry(wide * 0.8, wide, high, sides, 1).translate(x, from + high / 2, 0), white, 0.7, 1.1, RIGID)
  const all = (sides: number) => joined(arm(sides, 0, 0, 1, 0.075), arm(sides, 0.19, 0.42, 0.32, 0.05), arm(sides, -0.17, 0.32, 0.36, 0.05), painted(new CylinderGeometry(0.045, 0.045, 0.36, sides).rotateZ(Math.PI / 2).translate(0.01, 0.4, 0), white, 0.75, 1, RIGID))
  return { near: all(9), far: all(4) }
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
