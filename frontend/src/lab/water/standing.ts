import type { Scene } from 'three'
import type { LabSceneShares, LabWaterWall } from '../../types/lab'
import type { LabSolid } from '../../types/lab/solids'
import { holds } from '../physics/dams'
import { solidsOf } from '../field/solids'

// What a page stands in flowing water holds it back and is gone round, though the page says nothing of it: a house, a wall, a rock. What it gave to a world does
// so already (physics/dams.ts), and what moves or floats does not.

/** How often it is looked for what came, went or was moved, in seconds. */
const LOOKS = 0.5
/** No more than so many hold water at once: the largest of them. */
const MOST = 400
/** A wall holds a lake where it is so thick, in metres. */
const THICK = 1
/** A post narrower than this share of a cell is gone round unseen: the water is worked out so coarsely that it would stand there as a tower. */
const POST = 0.5

const given = (s: LabSolid) => { for (let o = s.of ?? null; o; o = o.parent) if (o.userData.inWorld) return true; return false }

export function standingIn(scene: Scene, block: NonNullable<LabSceneShares['barrier']>) {
  const shares = scene.userData as LabSceneShares
  const solids = solidsOf(scene)
  let held = new Map<LabSolid, LabWaterWall>()
  let [since, seen] = [Infinity, -1]
  return {
    step(dt: number, time: number) {
      since += dt
      if (since < LOOKS || !shares.bed) return
      since = 0
      solids.fresh(time)
      if (solids.changed === seen) return
      const metre = shares.metre ?? shares.land?.metre ?? 1
      const post = (POST * shares.bed.size) / (shares.bed.cells - 1)
      const found: { s: LabSolid; wide: number }[] = []
      solids.each((s) => {
        const [width, deep] = [2 * s.halfX, 2 * s.halfZ]
        if (Math.max(width, deep) >= post && !given(s) && holds({ x: s.x, z: s.z, width, deep, turn: Math.atan2(s.sin, s.cos), low: s.low, high: s.high }, shares.bed!, metre)) found.push({ s, wide: width * deep })
      })
      // Read after they were looked at: the first look is made when they are first asked for.
      seen = solids.changed
      if (found.length > MOST) found.sort((a, b) => b.wide - a.wide).length = MOST
      const now = new Map<LabSolid, LabWaterWall>()
      for (const { s } of found) {
        const [width, deep] = [2 * s.halfX, 2 * s.halfZ]
        now.set(s, held.get(s) ?? block(s.x, s.z, width, deep, Math.atan2(s.sin, s.cos), s.high, Math.min(width, deep) < THICK * metre))
      }
      for (const [s, wall] of held) if (!now.has(s)) wall.remove()
      held = now
    },
  }
}
