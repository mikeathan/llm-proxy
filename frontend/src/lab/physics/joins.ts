import { Quaternion, Vector3 } from 'three'
import type RAPIER from '@dimforge/rapier3d-compat'
import type { LabEngine as Engine, LabJoined as Joined } from '../../types/lab/physics'
import { vec } from '../vec'
import { alongX } from './bodies'
import type { Thing } from './thing'

// What holds things together (ADR-0193): a hinge, a ball in its cup, a rope, a spring, or no play at all.

/** A spring that is not described swings so often in a second with what hangs on it, and loses this share of what would stop it dead. */
const SWINGS = 1.5
const CALMS = 0.08

export function joinedBy(R: Engine, world: RAPIER.World, { a, b, options }: Joined): RAPIER.ImpulseJoint | null {
  if (!a.rigid || (b && !b.rigid)) return null
  const { kind = 'fixed' } = options
  const long = kind === 'rope' || kind === 'spring'
  const middle = (t: Thing) => t.middle.clone().applyQuaternion(t.q).add(t.p)
  const at = options.at ? vec(options.at).clone() : null
  const heldA = long || !at ? middle(a) : at
  // With nothing to hold on to, it hangs on the place itself.
  const heldB = long ? (b ? middle(b) : (at ?? heldA)) : heldA
  const other = b?.rigid ?? world.createRigidBody(R.RigidBodyDesc.fixed().setTranslation(heldB.x, heldB.y, heldB.z))
  const [turnA, turnB] = [a.q.clone().invert(), (b ? b.q.clone() : new Quaternion()).invert()]
  const inA = heldA.clone().sub(a.p).applyQuaternion(turnA)
  const inB = b ? heldB.clone().sub(b.p).applyQuaternion(turnB) : new Vector3()
  const away = options.length ?? heldA.distanceTo(heldB)
  const J = R.JointData
  let data: RAPIER.JointData
  if (kind === 'rope') data = J.rope(away, inA, inB)
  else if (kind === 'spring') {
    // A newton for a metre is a kilogram for a second twice, whatever the units of the scene are.
    const heavy = b && b.moves ? (a.kilos * b.kilos) / (a.kilos + b.kilos) : a.kilos
    const stiff = options.stiffness ?? heavy * (2 * Math.PI * SWINGS) ** 2
    data = J.spring(away, stiff, 2 * CALMS * Math.sqrt(stiff * heavy), inA, inB)
  } else if (kind === 'ball') data = J.spherical(inA, inB)
  else if (kind === 'hinge') data = J.revolute(inA, inB, new Vector3(1, 0, 0))
  else data = J.fixed(inA, turnA, inB, turnB)
  const joint = world.createImpulseJoint(data, a.rigid, other, true)
  if (kind === 'hinge') {
    const along = alongX(options.axis ? vec(options.axis) : new Vector3(0, 0, 1))
    joint.setLocalFrame1(inA, turnA.clone().multiply(along))
    joint.setLocalFrame2(inB, turnB.clone().multiply(along))
  }
  if (!long) joint.setContactsEnabled(false)
  return joint
}
