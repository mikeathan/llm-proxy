import { DataTexture, LinearFilter, LinearMipmapLinearFilter, RedFormat, UnsignedByteType } from 'three'
import type { CityRoad } from '../../../types/lab/city'
import type { LabStreetMap } from '../../../types/lab/land'

// The streets round a town as one picture (ADR-0231): each of its points holds how far it is to the edge of the nearest street. Laid on the land as strips, the
// streets of a great city were millions of triangles; painted from a picture of streets they were a blur from near. A distance stays sharp however near it is
// looked at, and the houses, the trees and the ground all read the same one, so that no house stands on a street that is painted.

/** Points along each side, and how far out from the middle they reach, in metres. */
const [POINTS, HALF] = [2048, 4000]
/** A distance is told from this far inside a street, in metres, in so many steps a metre. Past the last of them nothing is near. */
const [INSIDE, STEPS] = [12, 6]
const NOTHING = 255

/** Draws the streets, which are in metres from the middle. */
export function streetMapOf(lines: readonly CityRoad[]): LabStreetMap {
  const edge = new Uint8Array(POINTS * POINTS).fill(NOTHING)
  const cell = (2 * HALF) / POINTS
  const reach = NOTHING / STEPS - INSIDE
  const to = (v: number) => (v + HALF) / cell - 0.5
  for (const { width, line } of lines) for (let i = 0; i + 3 < line.length; i += 2) {
    const [ax, az, bx, bz] = [line[i]!, line[i + 1]!, line[i + 2]!, line[i + 3]!]
    const [dx, dz, far] = [bx - ax, bz - az, reach + width / 2]
    const long = dx * dx + dz * dz
    if (!long) continue
    for (let k = Math.max(0, Math.ceil(to(Math.min(az, bz) - far))); k <= Math.min(POINTS - 1, to(Math.max(az, bz) + far)); k++) {
      const z = (k + 0.5) * cell - HALF
      for (let j = Math.max(0, Math.ceil(to(Math.min(ax, bx) - far))); j <= Math.min(POINTS - 1, to(Math.max(ax, bx) + far)); j++) {
        const x = (j + 0.5) * cell - HALF
        const t = Math.max(0, Math.min(1, ((x - ax) * dx + (z - az) * dz) / long))
        const [ox, oz] = [x - ax - dx * t, z - az - dz * t]
        const v = (Math.sqrt(ox * ox + oz * oz) - width / 2 + INSIDE) * STEPS
        if (v < edge[k * POINTS + j]!) edge[k * POINTS + j] = Math.max(0, Math.round(v))
      }
    }
  }
  return { half: HALF, n: POINTS, edge, lines: lines.map(({ width, line }) => ({ width, line })) }
}

/** How far a place is from the edge of the nearest street, in metres and below 0 on it; null past the map. */
export function offStreet({ half, n, edge }: LabStreetMap, x: number, z: number): number | null {
  const [a, b] = [((x + half) / (2 * half)) * n - 0.5, ((z + half) / (2 * half)) * n - 0.5]
  const [i, k] = [Math.floor(a), Math.floor(b)]
  if (i < 0 || k < 0 || i >= n - 1 || k >= n - 1) return null
  const [u, w] = [a - i, b - k]
  const at = (p: number, q: number) => edge[q * n + p]!
  return ((at(i, k) * (1 - u) + at(i + 1, k) * u) * (1 - w) + (at(i, k + 1) * (1 - u) + at(i + 1, k + 1) * u) * w) / STEPS - INSIDE
}

const textureOf = (n: number, edge: Uint8Array) => {
  const texture = new DataTexture(edge, n, n, RedFormat, UnsignedByteType)
  texture.magFilter = LinearFilter
  texture.minFilter = LinearMipmapLinearFilter
  texture.generateMipmaps = true
  texture.unpackAlignment = 1
  texture.needsUpdate = true
  return texture
}
const NONE = textureOf(1, new Uint8Array([NOTHING]))
export const streetUniforms = (map: LabStreetMap | undefined) => ({ streetEdge: { value: map ? textureOf(map.n, map.edge) : NONE }, streetHalf: { value: map?.half ?? 0 } })

export const STREET_GLSL = `
uniform sampler2D streetEdge; uniform float streetHalf;
// How far it is to the edge of the nearest street, in metres; \`seen\` is as the picture has it at the size it is looked at.
float offStreet(vec2 m) { return textureLod(streetEdge, m / (2.0 * streetHalf) + 0.5, 0.0).r * ${(NOTHING / STEPS).toFixed(3)} - ${INSIDE.toFixed(1)}; }
float offSeen(vec2 m) { return texture2D(streetEdge, m / (2.0 * max(streetHalf, 1.0)) + 0.5).r * ${(NOTHING / STEPS).toFixed(3)} - ${INSIDE.toFixed(1)}; }
// Gardens and roofs along the streets, whichever way those run: each lot is found by how far off its street it is and how far along.
vec3 alongStreet(vec2 m, float off, float px, float built, vec3 open, float dry1, float dense1) {
  vec2 d = vec2(offStreet(m + vec2(5.0, 0.0)) - offStreet(m - vec2(5.0, 0.0)), offStreet(m + vec2(0.0, 5.0)) - offStreet(m - vec2(0.0, 5.0)));
  // In so many ways and no more: the distances are rounded, and a hair's breadth of turn moves a lot by metres so far from the middle.
  float way3 = floor(atan(d.y, d.x + 1e-4) * 2.5465 + 0.5) / 2.5465;
  vec2 away = vec2(cos(way3), sin(way3));
  float by = dot(m, vec2(-away.y, away.x)) / 15.0, lot = floor(by);
  vec2 who = vec2(lot, floor(way3 * 2.5465 + 0.5) + 17.0 * floor(dot(m, away) / 90.0));
  float d1 = dice(who), d2 = dice(who + 7.0), d3 = dice(who + 13.0);
  // Uneven in no squares: this ground is seen between the houses.
  float worn1 = texture2D(grain, m / 210.0).r, worn2 = texture2D(grain, m.yx / 1300.0).g;
  vec3 garden = mix(mix(vec3(0.075, 0.12, 0.035), vec3(0.19, 0.20, 0.08), d3), open, 0.35 + 0.5 * dry1);
  // In a great city what lies behind the houses is mostly yards.
  garden = mix(garden, vec3(0.21, 0.20, 0.185) * (0.6 + 0.8 * worn1), dense1 * (0.35 + 0.8 * smoothstep(0.3, 0.6, worn2)) * 0.8);
  vec2 q = abs(vec2((fract(by) - 0.5) * 15.0 - (d2 - 0.5) * 3.0, off - 9.5 - 2.5 * d1)) - vec2(3.6 + 2.2 * d3, 3.4 + d2);
  // Seen from near the houses themselves are there.
  float stands = step(d1, 0.2 + 0.75 * built) * smoothstep(0.35, 1.1, px) * step(7.5, length(d)), roof = stands * (1.0 - smoothstep(-px * 0.5, px * 0.5 + 0.1, max(q.x, q.y)));
  vec3 slate = dry1 > 0.6 ? vec3(0.55, 0.50, 0.42) * (0.7 + 0.5 * d2) : d2 < 0.35 ? vec3(0.30, 0.11, 0.065) : d2 < 0.62 ? vec3(0.085, 0.09, 0.105) : d2 < 0.84 ? vec3(0.36, 0.34, 0.31) : vec3(0.17, 0.10, 0.07);
  vec3 near1 = mix(garden * (1.0 - 0.4 * stands * (1.0 - smoothstep(0.0, 1.5, max(q.x - 1.8, q.y - 1.8)))), slate, roof);
  // Behind the last gardens of a block trees and sheds.
  near1 = mix(near1, garden * (0.45 + 0.8 * worn1), smoothstep(16.0, 22.0, off) * (1.0 - smoothstep(2.0, 6.0, px)) * 0.6);
  // From far off a neighbourhood has one tone, which goes over into the next without an edge.
  float tone = 0.5 + 0.25 * sin(m.x / 83.0 + 2.0 * sin(m.y / 131.0)) + 0.25 * sin(m.y / 71.0 + 1.7 * sin(m.x / 109.0));
  vec3 far1 = mix(mix(vec3(0.10, 0.135, 0.05), open, 0.3 + 0.6 * dry1), mix(vec3(0.29, 0.19, 0.145), vec3(0.33, 0.32, 0.31), tone), (0.2 + 0.25 * tone + 0.2 * built + 0.3 * dense1) * (1.0 - smoothstep(14.0, 28.0, off) * 0.6));
  far1 *= 1.0 + 0.9 * (worn1 - 0.5) * (1.0 - smoothstep(9.0, 30.0, px));
  return mix(near1, far1, smoothstep(2.5, 7.0, px));
}`
