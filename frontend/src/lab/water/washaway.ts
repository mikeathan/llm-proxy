import type { LabSceneShares, LabStage } from '../../types/lab'
import type { LabReactor } from '../../types/lab/field'
import { fieldOf } from '../field/field'

// What a flood does to what stands in it (ADR-0209): deep, fast water brings down the houses of a city, and the trees and houses of the land round it, with
// nothing of it written by the page.

/** How often it looks, in seconds. */
const EVERY = 0.4
/** Slower than this, in metres a second, water only stands there. */
const RUNS = 0.5
/** Depth times speed that nothing that lives stays near: as hard as brings a house of the land down. The surf of a wave of a metre reaches 5.6. */
const FEARED = 6
/** Where it runs that hard is noted in squares so wide, in metres. */
const COARSE = 8
/** Depth in metres times speed in metres a second that brings a low house down to the ground, and as much for each this many metres of its height. */
const WRECKS = 8
const STRONGER = 30
/** Less harm than this is not seen, and a building is harmed again only by this much more. */
const LEAST = 0.15
const MORE = 0.08
/** The land is looked at in squares this many of the water's cells wide, and no more than this many squares a side. */
const BLOCK = 4
/** Depth times speed that knocks a tree over, and that a house of the land does not stand. Surf that runs up a beach stays under them. */
const FELLS = 3
const FLATTENS = 6

/** What a flood does to the houses of a city. */
export function floodedCity(city: Pick<NonNullable<LabSceneShares['city']>, 'standing' | 'wash'>, sized: () => number): LabReactor {
  let borne = new Map<number, number>()
  return {
    flood(force, _seconds, spill) {
      city.standing.forEach((b, k) => {
        if (!(b.height > 0)) return
        const metre = sized()
        let [much, x, z] = [0, 0, 0]
        const [w, d] = [b.width / 2 + metre, b.depth / 2 + metre]
        const [cos, sin] = [Math.cos(b.turn), Math.sin(b.turn)]
        for (const [u, v] of [[w, 0], [-w, 0], [0, d], [0, -d]] as const) {
          const [px, pz] = [b.x + u * cos + v * sin, b.z - u * sin + v * cos]
          const here = force(px, pz, metre).much
          if (here > much) [much, x, z] = [here, px, pz]
        }
        const power = Math.min(1, much / WRECKS / (1 + b.height / metre / STRONGER))
        if (power < LEAST || power < (borne.get(k) ?? 0) + MORE) return
        borne.set(k, power)
        // From the side it came: the house leans away from it.
        const far = Math.hypot(x - b.x, z - b.z) || 1
        const near = 0.05 * metre
        city.wash(k, b.x + ((x - b.x) / far) * near, b.z + ((z - b.z) / far) * near, power)
        spill?.(x, z, Math.round(4 + 12 * power))
      })
    },
    dry() { borne = new Map() },
  }
}

/** What a flood does to the trees and houses of the land, square by square under the water that flows. */
export function floodedLand(shares: LabSceneShares, land: Pick<NonNullable<LabSceneShares['land']>, 'wash' | 'metre'>): LabReactor {
  let washed = new Map<number, number>()
  return {
    flood(force, _seconds, spill) {
      const { bed } = shares
      if (!land.wash || !bed) return
      const metre = shares.metre ?? land.metre ?? 1
      const cell = bed.size / (bed.cells - 1)
      const wide = BLOCK * cell
      const blocks = Math.ceil(bed.size / wide)
      for (let k = 0; k < blocks * blocks; k++) {
        const [x, z] = [((k % blocks) + 0.5) * wide - bed.size / 2, (Math.floor(k / blocks) + 0.5) * wide - bed.size / 2]
        const { much, runX, runZ } = force(x, z, metre)
        const hard = much > FLATTENS ? 2 : 1
        if (much <= FELLS || (washed.get(k) ?? 0) >= hard) continue
        washed.set(k, hard)
        // Only what stood there leaves anything to float.
        const knocked = land.wash(x, z, wide * 0.75, runX, runZ, hard > 1)
        if (knocked) spill?.(x, z, Math.min(8, knocked * 2))
      }
    },
    dry() { washed = new Map() },
  }
}

/** `spill`: what breaks off what comes down, to float away (wreckage.ts). */
export function washOf(stage: LabStage, spill?: (x: number, z: number, pieces: number) => void) {
  const shares = stage.scene.userData as LabSceneShares
  const field = fieldOf(stage)
  let since = 0

  /** How hard the water runs at a place: its depth times its speed, in metres. Nothing where it barely moves or where it is the sea's own. */
  function force(x: number, z: number, metre: number): { much: number; runX: number; runZ: number } {
    const felt = shares.water?.(x, z)
    // Without a world the water falls at 9.8 of the scene's units whatever they are (effects.ts), and so runs that much faster than real water of its depth.
    const pace = shares.gravity ? 1 : Math.sqrt(metre)
    const speed = felt?.flood ? (Math.hypot(felt.runX, felt.runZ) / metre) * pace : 0
    return speed > RUNS ? { much: (felt!.depth / metre) * speed, runX: felt!.runX, runZ: felt!.runZ } : { much: 0, runX: 0, runZ: 0 }
  }
  /** The places where it runs so hard, as of the last look: none without a flood, and then asking costs nothing. */
  let feared: { x: number; z: number }[] = []
  function look() {
    feared = []
    const { bed } = shares
    if (!bed) return
    const metre = shares.metre ?? shares.land?.metre ?? 1
    const wide = Math.max(COARSE * metre, bed.size / 40)
    for (let x = -bed.size / 2 + wide / 2; x < bed.size / 2; x += wide) for (let z = -bed.size / 2 + wide / 2; z < bed.size / 2; z += wide) {
      if (force(x, z, metre).much > FEARED) feared.push({ x, z })
    }
  }
  field.add({ surge: (x, z, within) => feared.find((at) => Math.hypot(at.x - x, at.z - z) < within) ?? null })
  return {
    step(dt: number) {
      since += dt
      if (since < EVERY) return
      since = 0
      look()
      field.flood(force, EVERY, spill)
    },
    reset() {
      since = 0
      feared = []
      field.dry()
    },
  }
}
