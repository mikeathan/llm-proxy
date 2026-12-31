// What a hill hides from a blast (ADR-0215): the ground rises over the line from where it went off to the top of what stands there. Nothing below a summit is
// hidden by its own slope.

/** How high over the ground a blast on it is taken to be, in metres. */
export const LOW = 2
/** Places of the line that are asked: no farther apart than so many metres, or a narrow ridge falls between them; never fewer nor more than these. */
const [APART, FEWEST, MOST] = [40, 12, 48]

export function behindHill(ground: (x: number, z: number) => number, from: { x: number; z: number; up?: number }, to: { x: number; z: number }, top: number, metre: number): boolean {
  const start = ground(from.x, from.z) + LOW * metre + (from.up ?? 0)
  const steps = Math.max(FEWEST, Math.min(MOST, Math.ceil(Math.hypot(to.x - from.x, to.z - from.z) / (APART * metre))))
  for (let i = 1; i < steps; i++) {
    const t = i / steps
    if (ground(from.x + (to.x - from.x) * t, from.z + (to.z - from.z) * t) > start + (top - start) * t) return true
  }
  return false
}
