// Where rain stands on a land: every cell of its heights is filled to the lowest rim it would have to run over to leave the square (a priority flood).

/** A heap of cells by the level they stand at, the lowest first. */
function heapOf() {
  const items: [number, number][] = []
  const swap = (a: number, b: number) => { [items[a], items[b]] = [items[b]!, items[a]!] }
  return {
    get size() { return items.length },
    push(level: number, cell: number) {
      let i = items.push([level, cell]) - 1
      for (let up = (i - 1) >> 1; i > 0 && items[up]![0] > level; i = up, up = (i - 1) >> 1) swap(i, up)
    },
    pop(): [number, number] {
      const top = items[0]!
      const last = items.pop()!
      if (!items.length) return top
      items[0] = last
      for (let i = 0; ;) {
        let least = i
        for (const c of [2 * i + 1, 2 * i + 2]) if (c < items.length && items[c]![0] < items[least]![0]) least = c
        if (least === i) return top
        swap(i, least)
        i = least
      }
    },
  }
}

/** How deep water stands at each cell of a square of `n` by `n` heights. */
export function depressions(n: number, height: Float32Array): Float32Array {
  const deep = new Float32Array(n * n)
  const seen = new Uint8Array(n * n)
  const open = heapOf()
  const reach = (cell: number, level: number) => {
    if (seen[cell]) return
    seen[cell] = 1
    const at = Math.max(level, height[cell]!)
    deep[cell] = at - height[cell]!
    open.push(at, cell)
  }
  for (let k = 0; k < n; k++) for (const cell of [k, n * (n - 1) + k, k * n, k * n + n - 1]) reach(cell, -Infinity)
  while (open.size) {
    const [level, cell] = open.pop()
    const x = cell % n
    for (const next of [x > 0 ? cell - 1 : -1, x < n - 1 ? cell + 1 : -1, cell - n, cell + n]) if (next >= 0 && next < n * n) reach(next, level)
  }
  return deep
}
