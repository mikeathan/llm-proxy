import type { Vector3 } from 'three'

// The jolt a camera gets when a blast's front reaches it (ADR-0210), after the impulses of game engines: hard at once, then dying away.

/** How long it lasts, in seconds. */
export const SHAKES_S = 1.8

/** Where the camera is pushed to, `age` seconds after the front got there, by so much at most; nothing once it is by. `out` is given back. */
export function jolt(age: number, most: number, out: Vector3): Vector3 {
  if (!(age >= 0) || age >= SHAKES_S) return out.set(0, 0, 0)
  const left = most * (1 - age / SHAKES_S) ** 2
  return out.set(Math.sin(age * 41) * 0.6, Math.sin(age * 53 + 1.7), Math.sin(age * 37 + 4.1) * 0.6).multiplyScalar(left)
}
