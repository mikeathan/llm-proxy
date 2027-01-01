import { BufferGeometry, Float32BufferAttribute } from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'
import type { LabHull } from '../../types/lab'

// A ship's hull as ships have it: a keel, a rounded turn up into flaring sides, a sheer that rises to the bow, a square stern and a pointed stem. It is
// lofted through cross sections, so it is one smooth skin; what lies under the water and what stands over it meet along the waterline.

const STATIONS = 28
/** Where the sides stop being parallel, along the length from the stern (0) to the stem (1). */
const [AFT, FORE] = [0.28, 0.66]
/** Under the water, from the keel up: how deep as a share of the draught, and how wide as a share of the beam. */
const UNDER: readonly [number, number][] = [[-1, 0], [-0.97, 0.5], [-0.82, 0.78], [-0.5, 0.9], [0, 0.95]]
/** Over it: how high as a share of the side there, and how wide. */
const OVER: readonly [number, number][] = [[0, 0.95], [0.45, 0.985], [1, 1]]

const geometryOf = (points: number[], index?: number[]) => {
  const geometry = new BufferGeometry()
  if (index) geometry.setIndex(index)
  geometry.setAttribute('position', new Float32BufferAttribute(points, 3))
  geometry.computeVertexNormals()
  return geometry
}

export function hullOf(long: number, wide: number, side: number, draught: number): LabHull {
  const at = (t: number) => (t - 0.5) * long
  const share = (x: number) => Math.max(0, Math.min(1, x / long + 0.5))
  const half = (t: number) => {
    if (t < AFT) return (wide / 2) * (0.78 + 0.22 * Math.sin(((t / AFT) * Math.PI) / 2))
    if (t <= FORE) return wide / 2
    return (wide / 2) * Math.max(0, 1 - ((t - FORE) / (1 - FORE)) ** 2.2)
  }
  const sheer = (t: number) => side * (1 + 0.45 * Math.max(0, (t - 0.68) / 0.32) ** 2 + 0.12 * Math.max(0, (0.2 - t) / 0.2) ** 2)
  /** A point of the skin: station, place in a section, side. */
  const skin = (section: readonly [number, number][], tall: (t: number) => number) => {
    const point = (i: number, k: number, s: number): [number, number, number] => {
      const t = i / STATIONS
      const [h, w] = section[k]!
      // The stem rakes: it reaches furthest at the deck, and the keel stops short of it.
      const rake = t > FORE ? ((t - FORE) / (1 - FORE)) ** 3 * long * 0.04 * Math.min(0, h < 0 ? h : h - 1) : 0
      return [at(t) + rake, h * tall(t), s * w * half(t)]
    }
    // Each side is one net of points, so that it is lit as the round skin it is; the two meet in an edge, at the keel and at the stem.
    const sides = [1, -1].map((s) => {
      const points: number[] = []
      const index: number[] = []
      for (let i = 0; i <= STATIONS; i++) for (let k = 0; k < section.length; k++) points.push(...point(i, k, s))
      for (let i = 0; i < STATIONS; i++) for (let k = 0; k + 1 < section.length; k++) {
        const a = i * section.length + k
        const [b, c, d] = [a + section.length, a + section.length + 1, a + 1]
        // Outward on each side.
        index.push(...(s > 0 ? [a, b, c, a, c, d] : [a, c, b, a, d, c]))
      }
      return geometryOf(points, index).toNonIndexed()
    })
    const stern: number[] = []
    // The stern is closed; the stem closes by itself.
    for (let k = 0; k + 1 < section.length; k++) {
      const [a, b, c, d] = [point(0, k, 1), point(0, k + 1, 1), point(0, k + 1, -1), point(0, k, -1)]
      for (const p of [a, b, c, a, c, d]) stern.push(...p)
    }
    return mergeGeometries([...sides, geometryOf(stern)])
  }
  const floor: number[] = []
  for (let i = 0; i < STATIONS; i++) {
    const [t, u] = [i / STATIONS, (i + 1) / STATIONS]
    // A little below the rim, which stands round it as a bulwark.
    const [y, z, x] = [sheer(t) - side * 0.06, half(t) * 0.985, at(t)]
    const [y2, z2, x2] = [sheer(u) - side * 0.06, half(u) * 0.985, at(u)]
    floor.push(x, y, z, x2, y2, z2, x2, y2, -z2, x, y, z, x2, y2, -z2, x, y, -z)
  }
  return {
    beam: (x) => half(share(x)),
    deck: (x) => sheer(share(x)) - side * 0.06,
    under: skin(UNDER, () => draught),
    over: skin(OVER, sheer),
    floor: geometryOf(floor),
  }
}
