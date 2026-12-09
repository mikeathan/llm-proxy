import { SCENE_LIMIT, SCENE_MAX_PATH, SCENE_MAX_TEXT, SCENE_PATH_DURATION } from '../../constants/canvas'
import type { Vec3 } from '../../types/canvas'

// The small checked pieces of the extras a message about a scene is taught (ADR-0129): clean words, outlines, curves and paths. Each is bounded, finite and
// clamped, and a piece that cannot make the shape (too few points) is null, so the solid is left out and counted, never drawn broken.

const clamp = (n: number) => Math.max(-SCENE_LIMIT, Math.min(SCENE_LIMIT, n))
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/g

/** A label's words: text only, control characters made spaces, trimmed, at most SCENE_MAX_TEXT characters; null when nothing is left. */
export function cleanText(v: unknown): string | null {
  if (typeof v !== 'string' && typeof v !== 'number') return null
  const text = String(v).replace(CONTROL, ' ').replace(/\s+/g, ' ').trim().slice(0, SCENE_MAX_TEXT)
  return text === '' ? null : text
}

/** A list of points of `dims` numbers: finite ones only, at most `max`, a point equal to the one before it dropped; null when fewer than `min` are left. */
export function pointsOf(v: unknown, dims: 2 | 3, min: number, max: number): number[][] | null {
  if (!Array.isArray(v)) return null
  const out: number[][] = []
  for (const p of v) {
    if (out.length === max) break
    if (!Array.isArray(p) || p.length < dims || !p.slice(0, dims).every((n) => typeof n === 'number' && Number.isFinite(n))) continue
    const point = p.slice(0, dims).map((n) => clamp(n as number))
    const last = out[out.length - 1]
    if (!last || point.some((n, i) => n !== last[i])) out.push(point)
  }
  return out.length >= min ? out : null
}

/** A smooth loop of 2 to SCENE_MAX_PATH points and how long a lap takes; null when the solid has no usable path. */
export function pathOf(path: unknown, duration: unknown): { path: Vec3[]; duration: number } | null {
  const points = pointsOf(path, 3, 2, SCENE_MAX_PATH)
  if (!points) return null
  const { fallback, min, max } = SCENE_PATH_DURATION
  const seconds = typeof duration === 'number' && Number.isFinite(duration) ? Math.max(min, Math.min(max, duration)) : fallback
  return { path: points.map((p) => [p[0] as number, p[1] as number, p[2] as number] as const), duration: seconds }
}
