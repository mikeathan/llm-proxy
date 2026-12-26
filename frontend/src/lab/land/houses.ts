import { BoxGeometry, BufferAttribute, BufferGeometry, Matrix4 } from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'
import type { LabPlantShapes } from '../../types/labLand'
import { FIXED, painted } from './shapes'

// The houses of villages and suburbs, in metres, with their front towards z: one shape with windows, a door and a chimney for near, one of a dozen faces for far.

const [TILE, SLATE, WINDOW, DOOR, WHITE] = ['#8a4c38', '#5a5c62', '#26313a', '#4b3527', '#ffffff']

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
/** Rows of windows on the front and the back, each a dark pane in a pale frame. */
function windows(w: number, d: number, storeys: number, across: number, door = true): BufferGeometry[] {
  const out: BufferGeometry[] = []
  for (const side of [1, -1]) for (let s = 0; s < storeys; s++) for (let i = 0; i < across; i++) {
    const x = ((i + 0.5) / across - 0.5) * w * 0.92
    if (door && side > 0 && !s && i === across >> 1) { out.push(box(x, 0, (side * d) / 2, 1.05, 2.1, 0.12, DOOR)); continue }
    out.push(box(x, 1 + s * 2.8, (side * d) / 2, 1.25, 1.4, 0.1, '#d9d5cc'), box(x, 1.1 + s * 2.8, (side * d) / 2, 1.05, 1.2, 0.16, WINDOW))
  }
  return out
}
const walls = (w: number, h: number, d: number, x = 0, z = 0) => box(x, -1.2, z, w, h + 1.2, d, WHITE, 0.72, 1.02)

export type HouseKind = 'cottage' | 'house' | 'flats' | 'church' | 'adobe'
const MAKE: Record<HouseKind, () => LabPlantShapes> = {
  cottage: () => {
    const base = () => [walls(9.5, 3.2, 7), ...roof(0, 0, 9.5, 7, 3.2, 3, TILE)]
    return { near: mergeGeometries([...base(), ...windows(9.5, 7, 1, 4), box(2.6, 4.6, -0.8, 0.8, 2.4, 0.8, '#7c5646')]), far: mergeGeometries(base()) }
  },
  house: () => {
    const base = () => [walls(9, 5.6, 8), ...roof(0, 0, 9, 8, 5.6, 2.9, SLATE), walls(4, 2.7, 5, 6.2, 0.6), ...roof(6.2, 0.6, 4, 5, 2.7, 1.5, SLATE)]
    return { near: mergeGeometries([...base(), ...windows(9, 8, 2, 4), box(-2.8, 6.8, -0.9, 0.9, 2.6, 0.9, '#6f5348'), box(6.2, 0, 3.1, 2.6, 2.1, 0.12, '#cfc9bd')]), far: mergeGeometries(base()) }
  },
  flats: () => {
    const base = () => [walls(17, 11.5, 11), box(0, 11.5, 0, 17.4, 0.7, 11.4, '#8d8a84')]
    const bands = [0, 1, 2, 3].flatMap((s) => [1, -1].map((z) => box(0, 1 + s * 2.8, z * 5.5, 15.6, 1.2, 0.14, '#6c7176')))
    return { near: mergeGeometries([...base(), ...windows(17, 11, 4, 7), box(4, 12.2, 1, 3, 2.2, 3, '#9b9993')]), far: mergeGeometries([...base(), ...bands]) }
  },
  church: () => {
    const tower = (w: number) => { const [y, t] = [15, 25]; const [a, b] = [-9.5 - w, -9.5 + w]; const p = [-9.5, t, 0]; return shape([a, y, w, b, y, w, ...p, b, y, w, b, y, -w, ...p, b, y, -w, a, y, -w, ...p, a, y, -w, a, y, w, ...p], SLATE) }
    const base = () => [walls(16, 6.5, 8.5), ...roof(0, 0, 16, 8.5, 6.5, 5, SLATE), walls(5, 15, 5, -9.5), tower(2.8)]
    return { near: mergeGeometries([...base(), ...[1, -1].flatMap((z) => [0, 1, 2, 3].map((i) => box(-5 + i * 3.6, 1.6, z * 4.25, 1.1, 3.4, 0.14, WINDOW))), box(-9.5, 0, 2.5, 1.7, 3, 0.14, DOOR), box(-9.5, 11, 2.5, 1.2, 2.2, 0.14, WINDOW)]), far: mergeGeometries(base()) }
  },
  adobe: () => {
    const base = () => [walls(9, 3.4, 8), box(0, 3.4, 0, 9.2, 0.35, 8.2, WHITE, 0.95, 0.95), walls(4.5, 6, 5, -1.6, -1)]
    return { near: mergeGeometries([...base(), ...windows(9, 8, 1, 3)]), far: mergeGeometries(base()) }
  },
}
export const houseOf = (kind: HouseKind) => MAKE[kind]()
export const HOUSE_WALLS = ['#d8cfbd', '#c9b698', '#e3ddd0', '#b98f73', '#a9634a', '#cdbfa6', '#bdb7ab', '#d6c08f'] as const
export const ADOBE_WALLS = ['#c79c6c', '#d3b083', '#b98858', '#dcc4a0'] as const
