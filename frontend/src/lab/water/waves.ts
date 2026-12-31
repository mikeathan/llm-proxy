import type { LabWave, LabWaveNumbers } from '../../types/lab'

// Waves of a sea that nothing flows in (ADR-0207): drawn by the graphics card, and worked out here by the same formula for whatever floats or asks how high
// the sea is. A wave keeps to its place and only rises and falls, so that there is one height over each place. Its crest is sharper than its trough.

export const MOST_WAVES = 6
/** How much sharper than a sine a crest is. */
export const SHARP = 1.6
/** Waves of the page's own go down to the still sea over this share of the square's side. */
export const CALMS = 0.1
const GRAVITY = 9.8

const finite = (v: unknown, or: number) => (typeof v === 'number' && Number.isFinite(v) ? v : or)

export function wavesOf(list: readonly LabWave[] | undefined, metre = 1): LabWaveNumbers[] {
  return (Array.isArray(list) ? list : []).slice(0, MOST_WAVES).flatMap((w: LabWave) => {
    const [height, length] = [finite(w?.height, 0), finite(w?.length, 0)]
    if (height <= 0 || length <= 0) return []
    const [x, z] = [finite(w.direction?.[0], 1), finite(w.direction?.[1], 0)]
    const long = Math.hypot(x, z) || 1
    const k = (2 * Math.PI) / length
    // As on deep water: long waves run faster.
    return [[(x / long) * k, (z / long) * k, Math.sqrt(GRAVITY * metre * k), height / 2] as LabWaveNumbers]
  })
}

/** 1 in the square, 0 at its edge. */
export function calmAt(size: number, x: number, z: number): number {
  const t = Math.max(0, Math.min(1, (size / 2 - Math.max(Math.abs(x), Math.abs(z))) / (size * CALMS)))
  return t * t * (3 - 2 * t)
}

export function waveAt(waves: readonly LabWaveNumbers[], x: number, z: number, time: number): number {
  let h = 0
  for (const [kx, kz, turn, half] of waves) h += half * (2 * (0.5 + 0.5 * Math.sin(kx * x + kz * z - turn * time)) ** SHARP - 1)
  return h
}

/** The same for the graphics card. `waves` holds what `wavesOf` gives, the rest of it zero; `side` is the square's, 0 where the water has no waves of this kind. */
export const WAVES_GLSL = `
uniform vec4 waves[${MOST_WAVES}]; uniform float side;
float waveAt(vec2 p) {
  float h = 0.0;
  for (int i = 0; i < ${MOST_WAVES}; i++) h += waves[i].w * (2.0 * pow(max(0.0, 0.5 + 0.5 * sin(dot(waves[i].xy, p) - waves[i].z * time)), ${SHARP.toFixed(2)}) - 1.0);
  float t = clamp((side * 0.5 - max(abs(p.x), abs(p.y))) / (side * ${CALMS.toFixed(2)}), 0.0, 1.0);
  return h * t * t * (3.0 - 2.0 * t);
}`
