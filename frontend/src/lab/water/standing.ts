import { Matrix4, type Scene } from 'three'
import type { LabFlowingWater, LabSceneShares, LabWaterWall } from '../../types/lab'
import type { LabSolid } from '../../types/lab/solids'
import { holds } from '../physics/dams'
import { solidsOf } from '../field/solids'
import { GONE } from '../land/stand/states'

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

/** A house of the library's own is gone round where it is so many cells wide both ways: a smaller one would close the street beside it too, and only narrows the way (narrows.ts). */
const HOUSE = 2
/** And no more than so many of those. */
const SMALL = 3000
/** With less than this share of its height left it is a heap, which water runs through. */
const HEAP = 0.4

const place = new Matrix4()
const given = (s: LabSolid) => { for (let o = s.of ?? null; o; o = o.parent) if (o.userData.inWorld) return true; return false }

/** `lie` is called when it is known what lies and grows on the land, and when that has changed. */
export function standingIn(scene: Scene, block: NonNullable<LabSceneShares['barrier']>, lie: () => void = () => {}, narrow?: LabFlowingWater['narrow']) {
  const shares = scene.userData as LabSceneShares
  const solids = solidsOf(scene)
  let held = new Map<LabSolid, LabWaterWall>()
  let [since, seen] = [Infinity, -1]
  /** The houses of the city and of the land, which speak for themselves (field/solids.ts): each lets the water through once it is down, and stops it again when
   *  it stands anew. */
  let houses: { stands: () => boolean; make: () => LabWaterWall; wall: LabWaterWall | null }[] | null = null
  let [ofCity, ofLand] = [shares.city, shares.land]
  function found(): NonNullable<typeof houses> {
    const { size, cells, land } = shares.bed!
    const cell = size / (cells - 1)
    const at = (v: number) => Math.max(0, Math.min(cells - 1, Math.round((v + size / 2) / cell)))
    const out: NonNullable<typeof houses> = []
    let [large, small] = [0, 0]
    const add = (x: number, z: number, width: number, deep: number, turn: number, high: () => number) => {
      const tall = high()
      if (Math.max(Math.abs(x), Math.abs(z)) > size / 2 || !(tall > 0)) return
      const whole = Math.min(width, deep) >= HOUSE * cell
      if (whole ? large++ >= MOST : !narrow || small++ >= SMALL) return
      const top = land[at(z) * cells + at(x)]! + tall
      out.push({ stands: () => high() > HEAP * tall, wall: null, make: () => (whole ? block(x, z, width, deep, turn, top, false) : narrow!(x, z, width, deep, turn, top)) })
    }
    for (const b of shares.city?.standing ?? []) add(b.x, b.z, b.width, b.depth, b.turn, () => b.height)
    shares.land?.roots?.(0, 0, size, (root) => {
      if (root.what !== 'house') return
      const e = root.place(place).elements
      const { min, max } = root.shape.boundingBox!
      add(root.x, root.z, (max.x - min.x) * Math.hypot(e[0]!, e[2]!), (max.z - min.z) * Math.hypot(e[8]!, e[10]!), Math.atan2(-e[2]!, e[0]!), () => (root.state === GONE ? 0 : root.high))
    })
    return out
  }
  function ownHouses() {
    if (!houses || ofCity !== shares.city || ofLand !== shares.land) {
      for (const h of houses ?? []) h.wall?.remove()
      ;[ofCity, ofLand] = [shares.city, shares.land]
      houses = found()
      lie()
      // What the land plants with the first picture is not there yet.
      shares.land?.planted?.(() => { ofLand = undefined })
    }
    for (const h of houses) {
      if (h.stands()) h.wall ??= h.make()
      else if (h.wall) { h.wall.remove(); h.wall = null }
    }
  }
  return {
    step(dt: number, time: number) {
      since += dt
      if (since < LOOKS || !shares.bed) return
      since = 0
      ownHouses()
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
