// What a hill hides from a blast (ADR-0215): the ground rises over the line from where it went off to the top of what stands there. Nothing below a summit is
// hidden by its own slope.

/** How high over the ground a blast on it is taken to be, in metres, and how many places of the line are asked. */
const [LOW, STEPS] = [2, 12]

export function behindHill(ground: (x: number, z: number) => number, from: { x: number; z: number; up?: number }, to: { x: number; z: number }, top: number, metre: number): boolean {
  const start = ground(from.x, from.z) + LOW * metre + (from.up ?? 0)
  for (let i = 1; i < STEPS; i++) {
    const t = i / STEPS
    if (ground(from.x + (to.x - from.x) * t, from.z + (to.z - from.z) * t) > start + (top - start) * t) return true
  }
  return false
}
