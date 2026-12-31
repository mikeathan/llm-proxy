// Where rain stands on a land, and where it runs: every cell of its heights is filled to the lowest rim it would have to run over to leave the square (a
// priority flood).

/** A heap of cells by the level they stand at, the lowest first. Its lists are kept for the next use: a map asks of tens of thousands of cells. */
export function heapOf() {
  const levels: number[] = []
  const cells: number[] = []
  let size = 0
  const put = (i: number, level: number, cell: number) => { levels[i] = level; cells[i] = cell }
  return {
    get size() { return size },
    /** The level of the lowest cell. */
    get least() { return levels[0]! },
    clear() { size = 0 },
    push(level: number, cell: number) {
      let i = size++
      for (let up = (i - 1) >> 1; i > 0 && levels[up]! > level; i = up, up = (i - 1) >> 1) put(i, levels[up]!, cells[up]!)
      put(i, level, cell)
    },
    /** Takes the lowest cell out. */
    pop(): number {
      const top = cells[0]!
      const [level, cell] = [levels[--size]!, cells[size]!]
      let i = 0
      for (let c = 1; c < size; c = 2 * i + 1) {
        if (c + 1 < size && levels[c + 1]! < levels[c]!) c++
        if (levels[c]! >= level) break
        put(i, levels[c]!, cells[c]!)
        i = c
      }
      put(i, level, cell)
      return top
    },
  }
}

/** How deep water stands at each cell of a square of `n` by `n` heights, the cells in the order they were filled, and for each the one it was reached from. */
function fill(n: number, height: Float32Array) {
  const deep = new Float32Array(n * n)
  const level = new Float32Array(n * n)
  const from = new Int32Array(n * n).fill(-1)
  const order: number[] = []
  const seen = new Uint8Array(n * n)
  const open = heapOf()
  const reach = (cell: number, over: number, by: number) => {
    if (seen[cell]) return
    seen[cell] = 1
    from[cell] = by
    const at = Math.max(over, height[cell]!)
    level[cell] = at
    deep[cell] = at - height[cell]!
    open.push(at, cell)
  }
  for (let k = 0; k < n; k++) for (const cell of [k, n * (n - 1) + k, k * n, k * n + n - 1]) reach(cell, -Infinity, -1)
  while (open.size) {
    const over = open.least
    const cell = open.pop()
    order.push(cell)
    const x = cell % n
    for (const next of [x > 0 ? cell - 1 : -1, x < n - 1 ? cell + 1 : -1, cell - n, cell + n]) if (next >= 0 && next < n * n) reach(next, over, cell)
  }
  return { deep, level, from, order }
}

export const depressions = (n: number, height: Float32Array): Float32Array => fill(n, height).deep

/** The eight cells round one, and how far each is. */
const ROUND = [[-1, -1], [0, -1], [1, -1], [-1, 0], [1, 0], [-1, 1], [0, 1], [1, 1]].map(([x, z]) => [x!, z!, Math.hypot(x!, z!)] as const)

/**
 * Where rain runs on its way off: each cell passes what has come to it down the steepest way over the filled hollows, and on the flat of one the way the
 * filling came. `flow` is how many cells drain through each, its own among them, and `ways` the direction it leaves by (x, z of each, 0 where it leaves
 * the square).
 */
export function drainage(n: number, height: Float32Array): { deep: Float32Array; flow: Float32Array; ways: Float32Array } {
  const { deep, level, from, order } = fill(n, height)
  const flow = new Float32Array(n * n).fill(1)
  const ways = new Float32Array(n * n * 2)
  // From the last filled, which lies highest, downwards: all that comes to a cell has come before it passes it on.
  for (let k = order.length - 1; k >= 0; k--) {
    const cell = order[k]!
    if (from[cell]! < 0) continue
    const [x, z] = [cell % n, Math.floor(cell / n)]
    let [down, steepest] = [from[cell]!, 0]
    for (const [dx, dz, far] of ROUND) {
      if (x + dx < 0 || x + dx >= n || z + dz < 0 || z + dz >= n) continue
      const next = cell + dx + dz * n
      const fall = (level[cell]! - level[next]!) / far
      if (fall > steepest) [down, steepest] = [next, fall]
    }
    const [dx, dz] = [(down % n) - x, Math.floor(down / n) - z]
    const long = Math.hypot(dx, dz)
    ways[2 * cell] = dx / long
    ways[2 * cell + 1] = dz / long
    flow[down]! += flow[cell]!
  }
  return { deep, flow, ways }
}
