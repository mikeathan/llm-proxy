import { DataTexture, NearestFilter, RedFormat, UnsignedByteType, Vector4 } from 'three'
import { randomOf } from '../city/invent'
import type { LabLandPlan, LabLandUse } from '../../types/lab/land'
import type { CityLand } from '../../types/lab/city'
import { smooth } from './relief'

// What the land round a scene is used for (ADR-0211): lakes, forests and parks, by the plan's seed. The houses, the roads and the trees ask here, and the
// shader of the ground paints by the same sums (GLSL below), so that no house stands in a lake and no street crosses what is painted as a wood.

export const MOST_LAKES = 6
/** Across a lake, in metres. */
const LAKE = { least: 90, more: 260 }
/** How far out lakes lie, in times the nearest that they may. */
const OUT = 3.5
/** How level the ground under a lake has to be, as a share of its radius. */
const LEVEL = 0.01
/** How much of the edge of a lake wanders, as a share of its radius. */
const WANDER = 0.22

const share = (v: number | undefined) => Math.max(0, Math.min(1, v ?? 0))

/** How wooded a place is, about -2 to 2: the same sum as `forestAt` in GLSL. */
function forestField(px: number, pz: number, s: number): number {
  // Bent twice over, or the woods come out as rows of like ovals.
  const [x, z] = [px + 260 * Math.sin(pz / 330 + s) + 90 * Math.sin(pz / 97), pz + 260 * Math.sin(px / 410) + 90 * Math.sin(px / 113 + s)]
  return Math.sin(x / 690 + s) * Math.sin(z / 610 - s * 1.7) + 0.7 * Math.sin((x + z) / 290 + s * 3.1) * Math.sin((x - z) / 370) + 0.45 * Math.sin(x / 131 + 2 * Math.sin(z / 149))
}
const parkField = (x: number, z: number, s: number) => Math.sin(x / 140 + s * 2.3 + Math.sin(z / 210)) * Math.sin(z / 125 + s + Math.sin(x / 260))

/** Where the shader and the sums here cut the two fields. */
const forestFrom = (much: number) => (much ? 1.25 - 1.3 * much : 9)
const parkFrom = (much: number) => (much ? 0.96 - 0.4 * much : 9)

/** Whether a block of the net of streets is built on, where so much of the land is: a town ends in whole neighbourhoods with open country between them, not
 * in single houses strewn about. The same sum as `builtBlock` in GLSL. */
export function builtBlock(i: number, k: number, built: number, s: number): boolean {
  return 0.5 + 0.25 * Math.sin(i * 1.7 + s + 2 * Math.sin(k * 0.9)) + 0.25 * Math.sin(k * 1.3 + s * 1.3 + 2 * Math.sin(i * 1.1)) < built * 1.3 - 0.08
}

/** The kinds of the real map (utils/lab/cityLand.ts, LAND): the frame does not take that file, which reads tiles. */
const [WATER, WOOD, PARK, BUILT, ROAD, WORKS] = [1, 2, 3, 4, 6, 7]
/** How closely houses stand among works and yards. */
const AT_WORKS = 0.5

/** The kind at a place in metres, or -1 past the map. */
export function kindAt(map: CityLand, x: number, z: number): number {
  const [i, j] = [x, z].map((v) => Math.floor(((v + map.half) / (2 * map.half)) * map.n)) as [number, number]
  return i < 0 || j < 0 || i >= map.n || j >= map.n ? -1 : map.kinds[j * map.n + i]!
}

/** How high the real ground lies at a place, in metres above the city; past the map as at its edge. */
export function riseAt({ half, m, rise }: CityLand, x: number, z: number): number {
  if (!rise) return 0
  const to = (v: number) => Math.max(0, Math.min(m - 1.001, ((v + half) / (2 * half)) * (m - 1)))
  const [a, b] = [to(x), to(z)]
  const [i, j, u, w] = [Math.floor(a), Math.floor(b), a % 1, b % 1]
  const at = (p: number, q: number) => rise[q * m + p]!
  return (at(i, j) * (1 - u) + at(i + 1, j) * u) * (1 - w) + (at(i, j + 1) * (1 - u) + at(i + 1, j + 1) * u) * w
}

/** Level under the city, which is drawn flat, and as the real ground lies from a little way out. */
export const realHeight = (map: CityLand, half: number, flat: number) => (x: number, z: number) => flat + riseAt(map, x, z) * smooth(1.15, 2.4, Math.max(Math.abs(x), Math.abs(z)) / half)

function textureOf(map: CityLand): DataTexture {
  const texture = new DataTexture(map.kinds, map.n, map.n, RedFormat, UnsignedByteType)
  texture.magFilter = texture.minFilter = NearestFilter
  texture.unpackAlignment = 1
  texture.needsUpdate = true
  return texture
}

export function landUseOf(plan: LabLandPlan): LabLandUse {
  const { metre, size, seed, height, level } = plan
  const town = plan.suburbs?.half ?? 0
  const random = randomOf(seed + 71)
  const lakes: Vector4[] = []
  const nearest = Math.max(size * 0.75, plan.town * 1.15)
  const want = Math.round(MOST_LAKES * share(plan.lakes))
  for (let k = 0; k < want * 20 && lakes.length < want; k++) {
    const r = (LAKE.least + LAKE.more * random()) * metre
    const [far, turn] = [nearest + r + nearest * (OUT - 1) * random(), random() * 6.283]
    const [x, z] = [Math.cos(turn) * far, Math.sin(turn) * far]
    const y = height(x, z)
    const rim = Array.from({ length: 8 }, (_v, i) => [x + Math.cos(i * 0.785) * r * (1 + WANDER), z + Math.sin(i * 0.785) * r * (1 + WANDER)] as const)
    const level1 = (level === null || y > level + 0.02 * size) && rim.every(([a, b]) => Math.abs(height(a, b) - y) < r * LEVEL && plan.allows(a, b))
    if (level1 && lakes.every((l) => Math.hypot(l.x - x, l.y - z) > (l.z + r) * 1.4)) lakes.push(new Vector4(x, z, r, random() * 6.283))
  }
  const [forest, park] = [forestFrom(share(plan.forests)), town ? parkFrom(share(plan.parks)) : 9]
  const s = seed % 100
  const map = plan.map
  /** The kind of the real map at a place of the plan's, or -1 where nothing real is known. */
  const real = (x: number, z: number) => (map ? kindAt(map, x / metre, z / metre) : -1)
  /** Whether a place is water of a lake; `by` metres round it count as well, for its shore. */
  function wetAt(x: number, z: number, by = 0): boolean {
    const kind = real(x, z)
    if (kind >= 0) return kind === WATER || (by > 0 && [[by, 0], [-by, 0], [0, by], [0, -by]].some(([a, b]) => real(x + a! * metre, z + b! * metre) === WATER))
    return lakes.some(({ x: cx, y: cz, z: r, w }) => {
      const [dx, dz] = [x - cx, z - cz]
      const off = Math.hypot(dx, dz)
      if (off > r * (1 + WANDER) + by * metre) return false
      const way = Math.atan2(dz, dx)
      return off < r * (1 + WANDER * (0.6 * Math.sin(2 * way + w) + 0.4 * Math.sin(5 * way + w * 2))) + by * metre
    })
  }
  return {
    lakes,
    seed: s,
    wetAt,
    forestAt: (x, z) => { const kind = real(x, z); return kind >= 0 ? kind === WOOD : !wetAt(x, z, 8) && forestField(x / metre, z / metre, s) > forest },
    // A real road is no place for a house either.
    parkAt: (x, z) => { const kind = real(x, z); return kind >= 0 ? kind === PARK || kind === ROAD : parkField(x / metre, z / metre, s) > park },
    builtOn: (x, z) => { const kind = real(x, z); return kind < 0 ? null : kind === BUILT ? 1 : kind === WORKS ? AT_WORKS : 0 },
    uniforms: { lake: { value: Array.from({ length: MOST_LAKES }, (_v, i) => lakes[i] ?? new Vector4(0, 0, 0, 0)) }, forestFrom: { value: forest }, parkFrom: { value: park }, useSeed: { value: s }, mapKinds: { value: map ? textureOf(map) : null }, mapHalf: { value: map ? map.half : 0 } },
  }
}

/** The same sums for the ground's shader; `metre` is declared there. */
export const USE_GLSL = `
uniform vec4 lake[${MOST_LAKES}]; uniform float forestFrom; uniform float parkFrom; uniform float useSeed; uniform sampler2D mapKinds; uniform float mapHalf;
// The kind of the real map at a place in metres, or -1. Its cells are bent a little, so their squares do not show.
float realKind(vec2 m) {
  if (mapHalf <= 0.0 || max(abs(m.x), abs(m.y)) >= mapHalf) return -1.0;
  vec2 p = m + 9.0 * sin(m.yx / 23.0) + 5.0 * sin(m.yx / 9.0);
  return floor(texture2D(mapKinds, p / (2.0 * mapHalf) + 0.5).r * 255.0 + 0.5);
}
float forestAt(vec2 p) { vec2 m = p + vec2(260.0 * sin(p.y / 330.0 + useSeed) + 90.0 * sin(p.y / 97.0), 260.0 * sin(p.x / 410.0) + 90.0 * sin(p.x / 113.0 + useSeed)); return sin(m.x / 690.0 + useSeed) * sin(m.y / 610.0 - useSeed * 1.7) + 0.7 * sin((m.x + m.y) / 290.0 + useSeed * 3.1) * sin((m.x - m.y) / 370.0) + 0.45 * sin(m.x / 131.0 + 2.0 * sin(m.y / 149.0)); }
float builtBlock(vec2 b, float built) { return step(0.5 + 0.25 * sin(b.x * 1.7 + useSeed + 2.0 * sin(b.y * 0.9)) + 0.25 * sin(b.y * 1.3 + useSeed * 1.3 + 2.0 * sin(b.x * 1.1)), built * 1.3 - 0.08); }
float parkAt(vec2 m) { return sin(m.x / 140.0 + useSeed * 2.3 + sin(m.y / 210.0)) * sin(m.y / 125.0 + useSeed + sin(m.x / 260.0)); }
// How far outside the nearest lake a place is, in units; below 0 in its water.
float lakeOff(vec2 p) {
  float off = 1e9;
  for (int i = 0; i < ${MOST_LAKES}; i++) {
    if (lake[i].z <= 0.0) continue;
    vec2 d = p - lake[i].xy;
    float way = atan(d.y, d.x + 1e-4);
    off = min(off, length(d) - lake[i].z * (1.0 + ${WANDER} * (0.6 * sin(2.0 * way + lake[i].w) + 0.4 * sin(5.0 * way + lake[i].w * 2.0))));
  }
  return off;
}`
