// Which still water is a river and which a sea (ADR-0223). Water that stands still in a scene was all taken for sea: what goes out over the edge of the square there goes out into more of it, a wave
// breaks by how deep it lies, and a flood is none. In the bed of a river none of that holds once a flood has gone over it: it is then the deepest part of the flood.
// So still water counts by how far it is from bank to bank, which is asked of the land alone and of no kind of scene.

/** Still water is a river where it is no wider than this share of the square from bank to bank, and a sea from the second on. */
const [RIVER, SEA] = [1 / 12, 1 / 6]
/** It is a part of the flood over it where that stands so much higher than it, as a share of its own depth; less than that is a river in spate. */
const DROWNS = 0.5
const PASSES = 3

/** The ways a width is measured in, as steps of cells along x and z: its banks are seldom along the grid. */
const WAYS = [[1, 0], [0, 1], [1, 1], [1, -1]] as const

export function channelsIn(n: number, still: Float32Array, depth: Float32Array) {
  /** How much of a river each cell is, 0 to 1, and whether that has still to be found. */
  const river = new Float32Array(n * n)
  let found = false
  function find() {
    found = true
    const widths = new Float32Array(n * n).fill(Infinity)
    const inside = (x: number, z: number) => x >= 0 && z >= 0 && x < n && z < n
    const wet = (x: number, z: number) => inside(x, z) && still[z * n + x]! > 0
    for (const [dx, dz] of WAYS) for (let z = 0; z < n; z++) for (let x = 0; x < n; x++) {
      // From one bank to the other: what runs out of the square has no other bank that is known of.
      if (!wet(x, z) || wet(x - dx, z - dz) || !inside(x - dx, z - dz)) continue
      let count = 1
      while (wet(x + count * dx, z + count * dz)) count++
      if (!inside(x + count * dx, z + count * dz)) continue
      const wide = count * Math.hypot(dx, dz)
      for (let k = 0; k < count; k++) {
        const i = (z + k * dz) * n + x + k * dx
        widths[i] = Math.min(widths[i]!, wide)
      }
    }
    /** How much of a sea each is: all of it where it is wide, and into a bay or the mouth of a river as far as a sea is wide, less and less. */
    const open = Float32Array.from(widths, (wide, i) => (still[i]! <= 0 ? 0 : wide < Infinity ? Math.max(0, Math.min(1, (wide - RIVER * n) / ((SEA - RIVER) * n))) : 1))
    const less = 1 / (SEA * n)
    const reach = (i: number, from: number) => { if (still[i]! > 0) open[i] = Math.max(open[i]!, open[from]! - less) }
    // Round the bends of a shore it takes more than one pass to and fro; where a river winds further than that it has long come to nothing.
    for (let pass = 0; pass < PASSES; pass++) {
      for (let i = 0; i < open.length; i++) { if (i % n) reach(i, i - 1); if (i >= n) reach(i, i - n) }
      for (let i = open.length - 1; i >= 0; i--) { if ((i + 1) % n) reach(i, i + 1); if (i < n * (n - 1)) reach(i, i + n) }
    }
    for (let i = 0; i < river.length; i++) river[i] = still[i]! > 0 ? 1 - open[i]! : 0
  }
  return {
    /** The land under the still water is another one. */
    moved() { found = false },
    /** How much the still water of a cell has become a part of the flood that runs over it, 0 to 1: nothing in a sea, and nothing in a river that only flows. */
    drowned(i: number): number {
      if (!found) find()
      return river[i] === 0 ? 0 : river[i]! * Math.max(0, Math.min(1, (depth[i]! - still[i]!) / (DROWNS * still[i]!)))
    },
  }
}
