import type { LabAlarm } from '../../types/lab/field'
import type { LabMember } from '../../types/lab/life'

// What a blast's wave does to one it reaches outside what it brings down (field.ts): thrown off their feet. One who is only knocked down gets up after a moment
// and makes off; one whom the flash has burnt stays down.

/** So long one lies before getting up, in seconds, and how fast one goes down and gets up, in shares of the way a second. */
const [LIES_S, FALLS, RISES] = [2.5, 3.5, 1.2]

/** Lets one fall, lie and get up by what the field says of the place; true while that keeps them from going anywhere. */
export function knocked(m: LabMember, harm: LabAlarm | null, dt: number): boolean {
  // Each blast throws one down once, also one who still lies from the blast before.
  if (harm?.felled && harm.by! > (m.struck ?? 0)) {
    m.struck = harm.by!
    m.lies = Math.max(m.lies ?? 0, harm.felled === 'hurt' ? Infinity : LIES_S)
  }
  const lying = m.lies! > 0
  if (lying) m.lies! -= dt
  m.down = lying ? Math.min(1, (m.down ?? 0) + dt * FALLS) : Math.max(0, (m.down ?? 0) - dt * RISES)
  if (!(m.down > 0)) return false
  m.speed = 0
  return true
}

/** One is run over or hit by something that moves: down for a moment. */
export function bowled(m: LabMember) {
  m.lies = Math.max(m.lies ?? 0, LIES_S)
}

/** Stands one up anew, as at the start. */
export function upright(m: LabMember) {
  Object.assign(m, { down: 0, lies: 0, struck: 0 })
}
