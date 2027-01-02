import { BoxGeometry, BufferAttribute, BufferGeometry, Matrix4 } from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'
import type { LabHouse, LabPlantShapes } from '../../types/lab/land'
import { FIXED, painted } from './shapes'
import { FOUNDATION } from './sites'

// The houses of villages and suburbs, in metres, with their front towards z: one shape with windows, a door and a chimney for near, one of a dozen faces for far.

const [TILE, SLATE, WINDOW, DOOR, WHITE] = ['#8a4c38', '#5a5c62', '#26313a', '#4b3527', '#ffffff']
const [FRAME, STONE] = ['#d9d5cc', '#8d877d']
const SHUTTERS = ['#3f5a46', '#5a3a30', '#34495c'] as const

const box = (x: number, y: number, z: number, w: number, h: number, d: number, color: string, low = 1, high = 1) => painted(new BoxGeometry(w, h, d).applyMatrix4(new Matrix4().setPosition(x, y + h / 2, z)), color, low, high, FIXED, color === WHITE)
function shape(points: readonly number[], color: string, own = false): BufferGeometry {
  const g = new BufferGeometry()
  g.setAttribute('position', new BufferAttribute(new Float32Array(points), 3))
  g.computeVertexNormals()
  return painted(g, color, 0.85, 1.05, FIXED, own)
}
/** A ridged roof over a house so wide and so deep, a little wider than it, and the two walls under its ends. */
function roof(x: number, z: number, w: number, d: number, y: number, rise: number, color: string): BufferGeometry[] {
  const [a, b, e, f, top] = [x - w / 2 - 0.35, x + w / 2 + 0.35, z - d / 2 - 0.45, z + d / 2 + 0.45, y + rise]
  const [low, m] = [y - 0.2, z]
  const ends = [x - w / 2, x + w / 2].flatMap((s, i) => { const p = [s, y, z - d / 2, s, y, z + d / 2, s, top - 0.15, m]; return i ? [...p.slice(3, 6), ...p.slice(0, 3), ...p.slice(6)] : p })
  return [shape([a, low, f, b, low, f, b, top, m, a, low, f, b, top, m, a, top, m, b, low, e, a, low, e, a, top, m, b, low, e, a, top, m, b, top, m], color), shape(ends, WHITE, true)]
}
/** Rows of windows on the front and the back: a dark pane in a pale frame, crossed by its bars, with a sill under it, a lintel over it and, on a small house,
 * a shutter at each side. All stands out from the wall, so that the sun gives the front its shadows. */
function windows(w: number, d: number, storeys: number, across: number, shutters = -1, door = true): BufferGeometry[] {
  const out: BufferGeometry[] = []
  for (const side of [1, -1]) for (let s = 0; s < storeys; s++) for (let i = 0; i < across; i++) {
    const x = ((i + 0.5) / across - 0.5) * w * 0.92
    const [z, y] = [(side * d) / 2, 1 + s * 2.8]
    if (door && side > 0 && !s && i === across >> 1) {
      // The door, the step before it and the little roof over it.
      out.push(box(x, 0, z, 1.05, 2.1, 0.12, DOOR), box(x, -0.2, z + 0.35, 1.5, 0.35, 0.7, STONE), box(x, 2.3, z + 0.4, 1.7, 0.14, 0.8, SLATE))
      continue
    }
    out.push(box(x, y, z, 1.25, 1.4, 0.1, FRAME), box(x, y + 0.1, z, 1.05, 1.2, 0.16, WINDOW))
    out.push(box(x, y + 0.08, z, 0.07, 1.24, 0.2, FRAME), box(x, y + 0.7, z, 1.09, 0.07, 0.19, FRAME))
    out.push(box(x, y - 0.12, z, 1.45, 0.12, 0.36, STONE), box(x, y + 1.4, z, 1.4, 0.18, 0.2, STONE))
    if (shutters >= 0) for (const hand of [-1, 1]) out.push(box(x + hand * 0.83, y, z, 0.38, 1.4, 0.22, SHUTTERS[shutters % SHUTTERS.length]!))
  }
  return out
}
const walls = (w: number, h: number, d: number, x = 0, z = 0) => box(x, -1.2, z, w, h + 1.2, d, WHITE, 0.72, 1.02)
/** The stone a house stands on, down to the lowest ground under it: on a slope much of it is seen. */
const plinth = (w: number, d: number, x = 0, z = 0) => box(x, -FOUNDATION, z, w + 0.24, FOUNDATION + 0.4, d + 0.24, STONE, 0.7, 1)

const MAKE: Record<LabHouse, () => LabPlantShapes> = {
  cottage: () => {
    const base = () => [plinth(9.5, 7), walls(9.5, 3.2, 7), ...roof(0, 0, 9.5, 7, 3.2, 3, TILE)]
    return { near: mergeGeometries([...base(), ...windows(9.5, 7, 1, 4, 0), box(2.6, 4.6, -0.8, 0.8, 2.4, 0.8, '#7c5646')]), far: mergeGeometries(base()) }
  },
  house: () => {
    const base = () => [plinth(9, 8), plinth(4, 5, 6.2, 0.6), walls(9, 5.6, 8), ...roof(0, 0, 9, 8, 5.6, 2.9, SLATE), walls(4, 2.7, 5, 6.2, 0.6), ...roof(6.2, 0.6, 4, 5, 2.7, 1.5, SLATE)]
    return { near: mergeGeometries([...base(), ...windows(9, 8, 2, 4, 2), box(-2.8, 6.8, -0.9, 0.9, 2.6, 0.9, '#6f5348'), box(6.2, 0, 3.1, 2.6, 2.1, 0.12, '#cfc9bd')]), far: mergeGeometries(base()) }
  },
  flats: () => {
    const base = () => [plinth(17, 11), walls(17, 11.5, 11), box(0, 11.5, 0, 17.4, 0.7, 11.4, '#8d8a84')]
    const bands = [0, 1, 2, 3].flatMap((s) => [1, -1].map((z) => box(0, 1 + s * 2.8, z * 5.5, 15.6, 1.2, 0.14, '#6c7176')))
    return { near: mergeGeometries([...base(), ...windows(17, 11, 4, 7), box(4, 12.2, 1, 3, 2.2, 3, '#9b9993')]), far: mergeGeometries([...base(), ...bands]) }
  },
  church: () => {
    const tower = (w: number) => { const [y, t] = [15, 25]; const [a, b] = [-9.5 - w, -9.5 + w]; const p = [-9.5, t, 0]; return shape([a, y, w, b, y, w, ...p, b, y, w, b, y, -w, ...p, b, y, -w, a, y, -w, ...p, a, y, -w, a, y, w, ...p], SLATE) }
    const base = () => [plinth(16, 8.5), plinth(5, 5, -9.5), walls(16, 6.5, 8.5), ...roof(0, 0, 16, 8.5, 6.5, 5, SLATE), walls(5, 15, 5, -9.5), tower(2.8)]
    return { near: mergeGeometries([...base(), ...[1, -1].flatMap((z) => [0, 1, 2, 3].map((i) => box(-5 + i * 3.6, 1.6, z * 4.25, 1.1, 3.4, 0.14, WINDOW))), box(-9.5, 0, 2.5, 1.7, 3, 0.14, DOOR), box(-9.5, 11, 2.5, 1.2, 2.2, 0.14, WINDOW)]), far: mergeGeometries(base()) }
  },
  adobe: () => {
    const base = () => [plinth(9, 8), walls(9, 3.4, 8), box(0, 3.4, 0, 9.2, 0.35, 8.2, WHITE, 0.95, 0.95), walls(4.5, 6, 5, -1.6, -1)]
    return { near: mergeGeometries([...base(), ...windows(9, 8, 1, 3, 1)]), far: mergeGeometries(base()) }
  },
}
export const houseOf = (kind: LabHouse) => MAKE[kind]()
export const HOUSE_WALLS = ['#d8cfbd', '#c9b698', '#e3ddd0', '#b98f73', '#a9634a', '#cdbfa6', '#bdb7ab', '#d6c08f'] as const
export const ADOBE_WALLS = ['#c79c6c', '#d3b083', '#b98858', '#dcc4a0'] as const
export const WHITE_WALLS = ['#f0ede5', '#ebe6da', '#f3f1eb', '#e4dbc6'] as const
