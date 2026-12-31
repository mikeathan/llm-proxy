import type { LabCityBuilding, LabCollapse, LabCollapseShows } from '../../types/lab/city'

// How a harmed house comes down (look.ts draws it). Each starts at its own moment, goes slowly at first and fast at last, breaks up as it goes and raises dust.
// It blackens only where there is heat, and only as it burns: what a blast alone brings down is grey with dust.

/** Seconds before a house starts: at least, and by its own chance so many more. */
const [SOONEST, SPREAD] = [0.15, 1.1]
/** Seconds it takes to come down: a low one, and so many more for each metre of height. */
const [TAKES, PER_METRE] = [1.4, 0.03]
/** Seconds of heat that turn a house black. */
const CHARS_S = 9
/** Seconds between the clouds of dust at the foot of a house that falls. */
export const DUST_S = 0.18

/** The dust of a house whose turn has not been set. */
const NOT_YET = -1

interface Fall { from: number; to: number; age: number; takes: number; leanX: number; leanZ: number; dust: number; t: number }

export function collapseOf(shows: LabCollapseShows): LabCollapse {
  const falling = new Map<LabCityBuilding, Fall>()
  /** Houses that have come down, or part of the way, at least once. */
  const broken = new Set<LabCityBuilding>()
  const heated = new Map<LabCityBuilding, { char: number; to: number }>()
  const luck = (b: LabCityBuilding) => (b.index * 0.7548776662 + 0.31) % 1
  const wear = (b: LabCityBuilding) => {
    const f = falling.get(b)
    // What of the house is still whole: none of it is, of one that is not falling.
    shows.wear(b.index, f && !broken.has(b) ? 1 - f.t : 0, heated.get(b)?.char ?? 0)
  }
  /** Which house is to raise the next dust, by another chance than when it starts. */
  const turn = (b: LabCityBuilding) => (b.index * 0.5698402909 + 0.17) % 1
  function fall(dt: number) {
    // Past what there is dust for the houses take turns: all at once they would use up every puff in one picture and leave none for the next.
    const many = Math.max(1, falling.size / shows.crowd)
    for (const [b, f] of falling) {
      f.age += dt
      if (f.age <= 0) continue
      f.t = Math.min(1, f.age / f.takes)
      const gone = f.t * f.t
      b.stands = f.from + (f.to - f.from) * gone
      f.dust = f.dust < 0 ? DUST_S * (many - 1) * turn(b) : f.dust - dt
      if (f.dust <= 0 && f.t < 1) {
        f.dust = DUST_S * many
        shows.dust(b, f.t, many)
      }
      if (f.t >= 1) {
        falling.delete(b)
        broken.add(b)
      }
      wear(b)
      shows.show(b, f.leanX * gone, f.leanZ * gone, f.t)
    }
  }
  function burn(dt: number) {
    for (const [b, h] of heated) {
      if (h.char >= h.to) continue
      h.char = Math.min(h.to, h.char + dt / CHARS_S)
      wear(b)
    }
  }
  return {
    /** Brings a house down to so much of its height, leaning as it goes. */
    bring(b, { to, leanX, leanZ }) {
      const f = falling.get(b)
      // One that is on its way goes on, only farther down: started anew it would stand whole again and wait.
      if (f) {
        const gone = f.t * f.t
        // From where the new end puts it at this same moment: it stands where it stood.
        if (to < f.to && gone < 1) [f.from, f.to] = [(b.stands - to * gone) / (1 - gone), to]
        return
      }
      const takes = TAKES + (b.height / shows.metre) * PER_METRE
      // One that already came down once does not wait, nor is it whole again: it only settles farther.
      falling.set(b, { from: b.stands, to, age: broken.has(b) ? 0 : -(SOONEST + SPREAD * luck(b)), takes, leanX, leanZ, dust: NOT_YET, t: 0 })
      wear(b)
    },
    heat(b, much) {
      const had = heated.get(b)
      heated.set(b, { char: had?.char ?? 0, to: Math.max(had?.to ?? 0, Math.min(1, much)) })
    },
    has: (b) => falling.has(b),
    /** Ends a fall where it is: the house was set from outside. */
    drop(b) {
      if (falling.delete(b)) wear(b)
    },
    mend(b) {
      broken.delete(b)
      heated.delete(b)
      wear(b)
    },
    step(dt) {
      fall(dt)
      burn(dt)
    },
    clear() {
      falling.clear()
      broken.clear()
      heated.clear()
    },
  }
}
