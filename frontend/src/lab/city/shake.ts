import type { Vector2 } from 'three'

// A quake, or a gale, in a city (city.sway): the page says how hard it is, and the buildings swing with it. A page tends to say the same at every step, which held
// as a lean bent the whole city over and left it so.

/** The most that what is 100 metres high moves to either side, in metres. */
const MOST = 6
/** So many swings a second, and how quickly it dies away once the page stops asking, a second. */
const [SWINGS, DIES] = [1.4, 4]

/** `moved` is what the walls are drawn with, in the city's metres; `metre` is one of those in the scene's units. */
export function shakeOf(moved: Vector2, metre: number) {
  let [x, z, time] = [0, 0, 0]
  const held = (v: unknown) => (Number(v) || 0) / metre
  return {
    set(toX: unknown, toZ: unknown) {
      const [a, b] = [held(toX), held(toZ)]
      const share = Math.min(1, MOST / (Math.hypot(a, b) || 1))
      ;[x, z] = [a * share, b * share]
    },
    /** Moves the walls on, and says by how many metres they swing. */
    step(dt: number) {
      if (!x && !z) return 0
      time += dt
      const turn = time * SWINGS * Math.PI * 2
      // Not quite in step along the two, so that it goes round rather than to and fro on one line.
      moved.set(x * Math.sin(turn), z * Math.sin(turn * 1.3 + 1))
      const left = Math.exp(-DIES * dt)
      ;[x, z] = Math.hypot(x, z) * left < 0.01 ? [0, 0] : [x * left, z * left]
      if (!x && !z) moved.set(0, 0)
      return Math.hypot(x, z)
    },
    reset() {
      ;[x, z, time] = [0, 0, 0]
      moved.set(0, 0)
    },
  }
}
