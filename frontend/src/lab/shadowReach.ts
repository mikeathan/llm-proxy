import { type DirectionalLight, Vector3 } from 'three'

// Where the shadows are sharp (ADR-0210), after the "shadow distance" of game engines: one shadow picture spread over a city of kilometres has dots as large as
// a car. So from near it is laid only round what is looked at, and from far off over all of it again.

/** It reaches so many times as far as the camera stands from what it looks at, and is never smaller than this share of the whole. */
const [REACH, LEAST] = [1.4, 1 / 16]
/** Above this share of the whole there is little to gain. */
const WHOLE = 0.6
/** It is laid anew when it would be this much larger or smaller, or its middle moves this share of itself. */
const [CHANGE, MOVED] = [1.25, 0.2]

export function shadowReachOf(sun: DirectionalLight, whole: { centre: Vector3; radius: number }) {
  const camera = sun.shadow.camera
  let now = { centre: whole.centre.clone(), radius: whole.radius }
  // What was set for the whole, taken when first laid anew: a part of the library may have set its own (city.ts).
  let set: { half: number; bias: number } | null = null
  const way = new Vector3()

  /** Says whether it was laid anew. */
  return (target: Vector3, off: number): boolean => {
    let radius = Math.min(whole.radius, Math.max(off * REACH, whole.radius * LEAST))
    const near = radius < whole.radius * WHOLE
    if (!near) radius = whole.radius
    const centre = near ? target : whole.centre
    if (radius / now.radius < CHANGE && now.radius / radius < CHANGE && centre.distanceTo(now.centre) < radius * MOVED) return false
    set ??= { half: camera.right, bias: sun.shadow.normalBias }
    now = { centre: centre.clone(), radius }
    way.copy(sun.position).sub(sun.target.position).normalize()
    sun.target.position.copy(centre)
    // As far up as for the whole: what stands high must not be cut off.
    sun.position.copy(centre).addScaledVector(way, whole.radius * 2)
    const half = set.half * (radius / whole.radius)
    camera.left = camera.bottom = -half
    camera.right = camera.top = half
    camera.updateProjectionMatrix()
    sun.target.updateMatrixWorld()
    sun.shadow.normalBias = set.bias * (radius / whole.radius)
    return true
  }
}
