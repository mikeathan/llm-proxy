import { G } from '../water'

// How finely water is worked out, and whose turn it is (ADR-0222). The time it takes goes with the squares, and where waves are quick for them with the steps of each picture too: a pool in
// squares a third smaller takes more than twice as long, and looks no better. A wide sea is another matter: its squares are tens of metres, the front of a wave is three of them long
// at the least, and a wave gets so little further in a picture that there is time to spare.

/** The most of a square that a wave may cross in two pictures for a sea to count as wide, and how long a picture takes where nothing holds it up. */
const [UNSEEN, PICTURE] = [1 / 8, 1 / 60]
/** The squares each way: of any water, and of a wide sea. A phone works out each of them more slowly. */
const CELLS = { full: 128, few: 96 }
const WIDE_CELLS = { full: 192, few: 144 }
/** In how many places each way the bed is asked for its depth. */
const SOUNDINGS = 24

/** How many squares water over such a ground is given each way, where the page does not say, and whether it is a `wide` sea: one whose waves are so slow for its finer squares that two pictures of
 * them look as one. That goes by the pace of a picture as it should be and not as it is, or a phone that fell behind would be given more to do. A flood over dry land is none, however shallow it lies.
 * Where the scene's gravity is not known yet, as its world is made after its sea, the strongest it may have counts. */
export function squaresOf(small: boolean, size: number, level: number, ground?: (x: number, z: number) => number, gravity = G): { cells: number; wide: boolean } {
  const of = small ? 'few' : 'full'
  if (!ground) return { cells: CELLS[of], wide: false }
  let deep = 0
  for (let k = 0; k < SOUNDINGS ** 2; k++) {
    const at = (i: number) => ((i + 0.5) / SOUNDINGS - 0.5) * size
    deep = Math.max(deep, level - (Number(ground(at(k % SOUNDINGS), at(Math.floor(k / SOUNDINGS)))) || 0))
  }
  const wide = deep > 0 && (2 * PICTURE * Math.sqrt(gravity * deep) * WIDE_CELLS[of]) / size <= UNSEEN
  return { cells: (wide ? WIDE_CELLS : CELLS)[of], wide }
}

/** To work out where the water flows, and then how it looks, takes about as long each. A phone `shares` them over two pictures of a wide sea. What `next` gives are the seconds the flow goes on, and
 * those its look does, or null where it is left as it was drawn. */
export function turnsOf(shares: boolean) {
  let [flows, looks] = [0, 0]
  let flowed = false
  return {
    next(dt: number): { flow: number; look: number | null } {
      flows += dt
      looks += dt
      const whole = !shares || !(dt > 0)
      // What has flowed is shown before it flows on.
      const [flow, look] = [whole || !flowed ? flows : 0, whole || flowed ? looks : null]
      if (flow) flows = 0
      if (look !== null) looks = 0
      flowed = !whole && !flowed
      return { flow, look }
    },
    reset() { flows = looks = 0; flowed = false },
  }
}
