import { Color, type ColorRepresentation } from 'three'
import type { LabFlowingWater } from '../../types/lab'
import { NOISE_SIDE } from '../looks/noise'

// What makes the Lab's water read as water: the waves the wind raises on it, the surf that runs up a shore, the lace of its foam, and a colour that is water's.

/** No water out of doors is as bright as paint: a page's colour is drawn this far toward the colour of real water. */
const [NATURAL, TOWARD] = ['#2c5f66', 0.4] as const
export const toned = (color: ColorRepresentation) => new Color(color).lerp(new Color(NATURAL), TOWARD)

/** A sea reaches the edge of its square: so much of the edge is under water. A lake or a river does not, and no surf rolls on its bank. */
const SEA_EDGE = 0.3
export function isSea(flow: LabFlowingWater | null, n: number): boolean {
  if (!flow) return false
  let wet = 0
  for (let k = 0; k < n; k++) for (const i of [k, n * (n - 1) + k, k * n, k * n + n - 1]) if (flow.depth[i]! > flow.film) wet++
  return wet / (4 * n) > SEA_EDGE
}

/** Water farther from dry land than this, in metres, is all one to the surf. */
export const FAR_OFF = 60
/** How far each cell of water is from dry land, in metres. The surf goes by this and not by the depth: a sea bed drops away within a cell. */
export function offShore(n: number, cell: number, film: number, depth: Float32Array, out: Float32Array): void {
  for (let i = 0; i < out.length; i++) out[i] = depth[i]! > film ? FAR_OFF : 0
  const across = cell * Math.SQRT2
  // Once down the square and once back up it: each cell takes the shortest way from those already done.
  for (const way of [1, -1]) {
    for (let row = 0; row < n; row++) for (let column = 0; column < n; column++) {
      const x = way > 0 ? column : n - 1 - column
      const z = way > 0 ? row : n - 1 - row
      const i = z * n + x
      let least = out[i]!
      if (least === 0) continue
      const [before, after] = [column > 0, column < n - 1]
      if (before) least = Math.min(least, out[i - way]! + cell)
      if (row > 0) {
        const line = i - way * n
        least = Math.min(least, out[line]! + cell)
        if (before) least = Math.min(least, out[line - way]! + across)
        if (after) least = Math.min(least, out[line + way]! + across)
      }
      out[i] = least
    }
  }
}

/** How many trains of waves the wind raises, from the shortest up: a phone's small dots show fewer, and it works out each more slowly. */
const TRAINS = { full: 5, few: 3 }

/** Needs `time`, `metre`, `grain` and `ripples`. All lengths are in metres, so a wave is as long on a small scene as on a wide one. What is looked up only in some
 * places says how much of the pattern a dot holds (`textureLod`, `textureGrad`): a plain look-up there has no neighbours to tell that by. */
export const looksOf = (small: boolean) => `
uniform float surf; varying float vShore;
// Wind waves: trains of several lengths, each a little off the wind, broken up by noise so that no rows are seen. Each fades before it is finer than a dot.
vec2 windAt(vec2 at, float dot1) {
  vec2 tilt = vec2(0.0);
  vec2 bent = at + (texture2D(grain, at / 170.0).rg - 0.5) * 22.0;
  float span = 4.3;
  for (int i = 0; i < ${small ? TRAINS.few : TRAINS.full}; i++) {
    float seen = 1.0 - smoothstep(0.2, 0.55, dot1 / span);
    if (seen <= 0.0) { span *= 1.9; continue; }
    float turn = 0.6 + 2.4 * fract(float(i) * 0.618) - 1.2, k = 6.2832 / span;
    vec2 way = vec2(cos(turn), sin(turn));
    float height = 0.55 + 0.9 * textureLod(grain, bent / (span * 7.0) + float(i) * 0.31, log2(max(1.0, dot1 / (span * 7.0) * ${NOISE_SIDE.toFixed(1)}))).g;
    float phase = dot(way, bent) * k - time * sqrt(9.8 * k);
    tilt += way * cos(phase) * (0.5 + 0.5 * sin(phase)) * height * 0.11 * seen;
    span *= 1.9;
  }
  return tilt;
}
// Surf: bands of white that run up to the land, one after another, torn where the noise says. "off" is how far the land is, in metres.
float surfAt(vec2 at, float off, float deep, float dot1) {
  float near = (1.0 - smoothstep(6.0, 34.0, off)) * smoothstep(0.0, 0.12, deep);
  if (near <= 0.0) return 0.0;
  float lod = log2(max(0.001, dot1 * ${NOISE_SIDE.toFixed(1)}));
  float ragged = textureLod(grain, at / 45.0, lod - log2(45.0)).r, broken = textureLod(grain, at / 19.0 + 0.53, lod - log2(19.0)).g;
  float band = pow(0.5 + 0.5 * sin(off * 0.42 + time * 1.6 + ragged * 7.0), 6.0);
  return near * max(band * smoothstep(0.32, 0.62, broken), 0.75 * (1.0 - smoothstep(1.0, 9.0, off + ragged * 6.0 - 3.0)));
}
// Foam lies in threads round dark eyes before it is ever a sheet.
float laceThreads(vec2 p, vec2 dx, vec2 dy) {
  float a = 1.0 - smoothstep(0.02, 0.11, abs(textureGrad(grain, p * 7.0 + 0.19, dx * 7.0, dy * 7.0).r - 0.5));
  float b = 1.0 - smoothstep(0.02, 0.13, abs(textureGrad(grain, p * 17.0 + 0.63, dx * 17.0, dy * 17.0).g - 0.5));
  return max(a, b * 0.8);
}`
