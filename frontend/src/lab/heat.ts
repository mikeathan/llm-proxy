import type { Color } from 'three'

// The colour of what is hot, for all of the library: from a dull red through orange to a bright yellow, brighter than white from the middle on, so that it shines
// on a stage with glow. The same sums for a material and for a shader.

const SHINE = [2.3, 0.62, 0.045] as const
const FADES = [1.6, 3.2, 6] as const

/** What glows is seen by its own light: the light of the day on a pale thing would make its red pink. So much is left of its own colour. */
export const ownColour = (heat: number) => 1 - 0.92 * Math.min(1, Math.max(0, heat) * 2)

/** The light of something that hot, from 0 to 1. */
export const heatColour = (heat: number, into: Color): Color => {
  const h = Math.max(0, Math.min(1, heat))
  return into.setRGB(SHINE[0] * h ** FADES[0], SHINE[1] * h ** FADES[1], SHINE[2] * h ** FADES[2])
}
export const HEAT_GLSL = `vec3 heatColour(float h) { return vec3(${SHINE.join(', ')}) * pow(vec3(clamp(h, 0.0, 1.0)), vec3(${FADES.map((f) => f.toFixed(1)).join(', ')})); }
float ownColour(float h) { return 1.0 - 0.92 * min(1.0, h * 2.0); }`
