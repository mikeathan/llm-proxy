// What a wave loses where it breaks (ADR-0219). The shallow water rules know no breaking: a wave that runs up a shore or strikes a wall keeps all of its force there, piles up, falls back
// and rings for minutes in waves a few cells long, which no water does. Real water tumbles and spends it. So where water near a shore or something solid heaps up more than the water
// beside it does, it pushes back, and where it runs apart more, it holds on: a viscosity for what is pressed together, as Kennedy and others (2000) give it for breaking
// waves, and for short waves most of all. What a long wave heaps up it heaps up everywhere alike, and keeps the most of.
// It is a pressure between two cells, so no water is made or lost. Far out at sea there is none, and a wave keeps its height; near a shore or something solid, and wherever water runs over
// land, there is, whatever it meets there: a house, a wall, a hillside. No kind of scene or thing is asked for.

/** How strong it is at the shore, in cells and in the speed of the water's own waves. */
const LOSES = 2.5
/** How much of what the water round a cell does alike is left out of it in the sea: all of it, and quick waves went on bouncing at the shore; none, and a tsunami flooded 40% less land. */
const ALIKE = 0.8
/** And on land, where the ground itself holds a flood back: all of it. */
const ALIKE_ON_LAND = 1
/** So many cells from the shore, or from what is solid, it has gone to nothing. */
const SURF_CELLS = 8
/** No more of it than this in a step (speed times time by the cell, squared), or it would itself make what it is to take away. */
const STEADY = 0.12
/** And no more push than of water of this share of the depth. */
const MOST = 0.5

interface Flowing { n: number; film: () => number; cell: number; depth: Float32Array; sea: Float32Array; solid: Uint16Array; alongX: Float32Array; alongZ: Float32Array }

/** `push` is how much higher each cell counts for what it presses on the ones beside it. */
export function breakingIn({ n, film, cell, depth, sea, solid, alongX, alongZ }: Flowing) {
  const push = new Float32Array(n * n)
  /** How fast the water of each cell heaps up, as it is pressed together. */
  const came = new Float32Array(n * n)
  /** How near the shore or something solid each cell lies, 1 there and on all land and 0 far off; and whether that still has to be found. */
  const near = new Float32Array(n * n)
  /** The outermost cells. What leaves over the edge of the square runs over no side that is known here: they only seemed to fill, and pushed back whatever flood came to them. */
  const outer = Uint8Array.from({ length: n * n }, (_o, i) => (i % n === 0 || (i + 1) % n === 0 || i < n || i >= n * (n - 1) ? 1 : 0))
  let found = false
  function find() {
    found = true
    const wet = (i: number) => sea[i]! > 0
    for (let i = 0; i < near.length; i++) {
      const x = i % n
      const shore = (x > 0 && wet(i - 1) !== wet(i)) || (x < n - 1 && wet(i + 1) !== wet(i)) || (i >= n && wet(i - n) !== wet(i)) || (i < n * (n - 1) && wet(i + n) !== wet(i))
      near[i] = solid[i] || shore ? 1 : 0
    }
    const less = 1 / SURF_CELLS
    for (let i = 0; i < near.length; i++) near[i] = Math.max(near[i]!, i % n ? near[i - 1]! - less : 0, i >= n ? near[i - n]! - less : 0)
    for (let i = near.length - 1; i >= 0; i--) near[i] = Math.max(near[i]!, (i + 1) % n ? near[i + 1]! - less : 0, i < n * (n - 1) ? near[i + n]! - less : 0)
    for (let i = 0; i < near.length; i++) if (!wet(i)) near[i] = 1
  }
  /** What counts as no water, which goes by the scene's own film: a fixed depth would make a wide scene another one than a small. */
  let thin = 0
  const flows = (i: number) => depth[i]! > thin && !solid[i]
  /** Whether it runs on to dry ground beside it, which is no breaking: held back there, a flood lost its front. */
  function runsOn(i: number) {
    const dry = (j: number) => !solid[j] && sea[j]! <= 0 && depth[j]! < thin
    return dry(i) || (i % n > 0 && dry(i - 1)) || ((i + 1) % n > 0 && dry(i + 1)) || (i >= n && dry(i - n)) || (i < n * (n - 1) && dry(i + n))
  }
  /** How fast the water round a cell heaps up, on the whole. */
  function beside(i: number) {
    let [sum, count] = [0, 0]
    const add = (j: number) => { if (flows(j)) { sum += came[j]!; count++ } }
    if (i % n) add(i - 1)
    if ((i + 1) % n) add(i + 1)
    if (i >= n) add(i - n)
    if (i < n * (n - 1)) add(i + n)
    return count ? sum / count : 0
  }
  return {
    push,
    /** The walls or the sea bed are other ones. */
    moved() { found = false },
    step(h: number, gravity: number) {
      if (!found) find()
      const area = cell * cell
      const steady = (STEADY * cell) / h
      thin = film()
      for (let i = 0; i < came.length; i++) came[i] = flows(i) && !outer[i] ? ((i % n ? alongX[i - 1]! : 0) - alongX[i]! + (i >= n ? alongZ[i - n]! : 0) - alongZ[i]!) / area : 0
      for (let i = 0; i < push.length; i++) {
        if (near[i] === 0 || !flows(i) || outer[i] || (sea[i]! <= 0 && runsOn(i))) { push[i] = 0; continue }
        const d = depth[i]!
        const pace = Math.sqrt(gravity * d)
        const heaped = (Math.min(LOSES * near[i]!, steady / pace) * cell * (came[i]! - (sea[i]! > 0 ? ALIKE : ALIKE_ON_LAND) * beside(i))) / pace
        push[i] = Math.max(-MOST * d, Math.min(MOST * d, heaped))
      }
    },
  }
}
