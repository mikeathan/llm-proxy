import { Box3, type Object3D, Vector3 } from 'three'
import { wakeOf } from './wake'
import type { LabFloatOptions, LabStage } from '../../types/lab'

// What rides a water with no engine of physics (ADR-0207): an object takes its height, its pitch and its roll from the surface under its ends and sides. The page
// goes on saying where it is and which way it points (position.x, position.z, rotation.y). Things that collide or sink are fx.world's.

/** How quickly it follows the surface, a second: a heavy hull answers late. */
const EASE = 4
/** A move of more than this many of its lengths in one step is a jump, not a voyage. */
const JUMP = 2

/** How long it is along its own x, how wide along its z. */
function sizeOf(object: Object3D): { long: number; wide: number } {
  const turn = object.rotation.clone(), at = object.position.clone()
  object.rotation.set(0, 0, 0)
  object.position.set(0, 0, 0)
  object.updateMatrixWorld(true)
  const size = new Box3().setFromObject(object).getSize(new Vector3())
  object.rotation.copy(turn)
  object.position.copy(at)
  return { long: size.x || 1, wide: size.z || 1 }
}

export function floatsOn(stage: LabStage, surface: (x: number, z: number) => number, level: number) {
  return (object: Object3D, options: LabFloatOptions = {}) => {
    object.rotation.reorder('YXZ')
    // What floats is no building that water can break (ruin.ts).
    object.userData.afloat = true
    let size: ReturnType<typeof sizeOf> | null = null
    let wake: ReturnType<typeof wakeOf> | null = null
    let lift = options.lift
    let [before, y, pitch, roll] = [-Infinity, 0, 0, 0]
    const was = new Vector3()
    let gone = false
    stage.onFrame((dt, time) => {
      if (gone) return
      size ??= sizeOf(object)
      lift ??= object.position.y - level
      const { x, z } = object.position
      const [cos, sin] = [Math.cos(object.rotation.y), Math.sin(object.rotation.y)]
      const [half, side] = [size.long * 0.4, size.wide * 0.45]
      const under = (ahead: number, right: number) => surface(x + cos * ahead + sin * right, z - sin * ahead + cos * right)
      const [bow, stern, starboard, port, middle] = [under(half, 0), under(-half, 0), under(0, side), under(0, -side), under(0, 0)]
      // Start again, or the first step: where the surface puts it, at once.
      const fresh = time < before || before === -Infinity
      const jumped = fresh || Math.hypot(x - was.x, z - was.z) > size.long * JUMP
      const ease = fresh ? 1 : 1 - Math.exp(-dt * EASE)
      y += ((bow + stern + starboard + port + 2 * middle) / 6 - y) * ease
      pitch += (Math.atan2(bow - stern, 2 * half) - pitch) * ease
      roll += (-Math.atan2(starboard - port, 2 * side) - roll) * ease
      object.position.y = y + lift
      // Turned in this order, z lifts the end along its x and x the side along its z.
      object.rotation.z = pitch
      object.rotation.x = roll
      if (options.wake !== false) {
        const speed = jumped || !(dt > 0) ? 0 : Math.hypot(x - was.x, z - was.z) / dt
        wake ??= speed > 0 ? wakeOf(stage, surface, size) : null
        if (jumped) wake?.clear()
        wake?.step(dt, x, z, cos, -sin, speed)
      }
      was.set(x, 0, z)
      before = time
    })
    return { remove: () => { gone = true; wake?.clear() } }
  }
}
