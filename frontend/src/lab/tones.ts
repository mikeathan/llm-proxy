import { Color, CustomToneMapping, ShaderChunk, type ToneMapping } from 'three'

// How the stage shows colours brighter than white. three.js's neutral way, which the chat's scenes have, mixes white into them: a glowing orange came out salmon
// pink, whatever the page did (2026-12-27). Here a bright colour keeps its hue, and the brighter it is the more each of red, green and blue nears its end by
// itself, as on film: fire goes from red through orange and yellow to white. What is not bright, and any grey, is as it is there.

const START = 0.76
/** How soon a colour leaves its hue as it gets brighter. */
const TURNS = 0.35
const BLEND = 'vec3 CustomToneMapping( vec3 color ) {'
const PLAIN = `${BLEND} return color; }`
const KEPT = `${BLEND}
  color *= toneMappingExposure;
  float x = min(color.r, min(color.g, color.b));
  color = max(color - (x < 0.08 ? x - 6.25 * x * x : 0.04), 0.0);
  float peak = max(color.r, max(color.g, color.b));
  if (peak < ${START}) return color;
  const float d = 1.0 - ${START};
  vec3 film = mix(color, 1.0 - d * d / (max(color, ${START}) + d - ${START}), step(${START}, color));
  float turns = 1.0 - 1.0 / (1.0 + ${TURNS} * (peak - ${START}));
  return mix(color * (1.0 - d * d / (peak + d - ${START})) / peak, film, turns);
}`

/** The same sums in numbers, for one linear colour. */
export function toned(color: readonly [number, number, number]): number[] {
  const x = Math.min(...color)
  const off = x < 0.08 ? x - 6.25 * x * x : 0.04
  const d = 1 - START
  const bent = (c: number) => (c < START ? c : 1 - (d * d) / (c + d - START))
  const plain = color.map((c) => Math.max(0, c - off))
  const peak = Math.max(...plain)
  if (peak < START) return plain
  const turns = 1 - 1 / (1 + TURNS * (peak - START))
  return plain.map((c) => ((c * bent(peak)) / peak) * (1 - turns) + bent(c) * turns)
}

/** Before the first material is made: the shaders of a stage are put together from this text. */
export function keepHues(renderer: { toneMapping: ToneMapping }) {
  ShaderChunk.tonemapping_pars_fragment = ShaderChunk.tonemapping_pars_fragment.replace(PLAIN, KEPT)
  renderer.toneMapping = CustomToneMapping
}

/** However dark a sky a page asks for, its key light stays this bright (linear), in its own hue: a storm by night was a black picture. */
const DIMMEST = 0.22
const lightOf = (c: Color) => 0.2126 * c.r + 0.7152 * c.g + 0.0722 * c.b
export const seenBy = (color: Color) => {
  const own = lightOf(color)
  return own >= DIMMEST ? color.clone() : own > 1e-4 ? color.clone().multiplyScalar(DIMMEST / own) : new Color().setScalar(DIMMEST)
}

/** A sky darker than this (linear, at its horizon) lights as though it were this bright, but no more than so many times over. */
const DIMMEST_SKY = 0.06
const MOST_LIFT = 4
export const liftOf = (horizon: Color) => Math.min(MOST_LIFT, Math.max(1, DIMMEST_SKY / Math.max(1e-4, lightOf(horizon))))

/** No ground but snow gives back more of the light than this (linear): a lighter one is a white sheet in the sun. */
const GROUND_MOST = 0.55
export function grounded<T extends object>(colors: T): T {
  return Object.fromEntries(Object.entries(colors).map(([name, given]) => {
    if (name === 'snow') return [name, given]
    const color = new Color(given as string)
    const own = lightOf(color)
    return [name, own > GROUND_MOST ? `#${color.multiplyScalar(GROUND_MOST / own).getHexString()}` : given]
  })) as T
}
