import type { LabFlowingWater, LabSceneShares } from '../../types/lab'
import type { LabCover } from '../../types/lab/land'
import { ROUGH } from './water'

// What water runs over: a street lets it race, a wood holds it back, sand drinks it. After the tables of Manning's number that engineers of floods go by (Chow, 1959), squared
// as water.ts takes it. Said for each cell of the water by what lies and grows there, whatever scene that is.

const square = (v: number) => v * v
/** How rough each ground is, and how fast water seeps into it beside a field. */
const COVERS: Record<LabCover, readonly [number, number]> = {
  paved: [square(0.016), 0.2], sand: [square(0.025), 4], grass: [ROUGH, 1], rock: [square(0.045), 0.3], snow: [square(0.03), 0.6],
}
/** Between trunks and undergrowth, and among houses too small to be gone round one by one. */
const [WOOD, HOUSES] = [square(0.11), square(0.09)]
/** So much ground a tree holds with its brush and its roots, and a house with its garden and its walls, in square metres. */
const [TREE, LOT] = [45, 300]

/** Writes it for every cell of the water. It is asked again when what stands there has changed. */
export function coverOf(flow: Pick<LabFlowingWater, 'rough' | 'soaks' | 'xOf' | 'zOf' | 'indexOf' | 'cell'>, size: number, n: number, shares: LabSceneShares): void {
  const { land, city } = shares
  const metre = shares.metre ?? land?.metre ?? 1
  const { rough, soaks } = flow
  const grown = new Float32Array(n * n)
  const built = new Float32Array(n * n)
  const area = (flow.cell / metre) ** 2
  for (const roots of [land?.roots, city?.roots]) roots?.(0, 0, size, ({ x, z, what }) => {
    if (what === 'rock' || Math.max(Math.abs(x), Math.abs(z)) > size / 2) return
    const i = flow.indexOf(x, z)
    if (what === 'tree') grown[i]! += TREE / area
    else built[i]! += LOT / area
  })
  for (let i = 0; i < rough.length; i++) {
    const [x, z] = [flow.xOf(i), flow.zOf(i)]
    const streets = city && Math.max(Math.abs(x), Math.abs(z)) < city.ground.half
    const [holds, drinks] = COVERS[streets ? 'paved' : land?.cover?.(x, z) ?? 'grass']
    const [trees, houses] = [Math.min(1, grown[i]!), Math.min(1, built[i]!)]
    // What stands there and what lies under it hold the water back together.
    rough[i] = Math.max(holds, holds + (WOOD - holds) * trees, holds + (HOUSES - holds) * houses)
    soaks[i] = drinks
  }
}
