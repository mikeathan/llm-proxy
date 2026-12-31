import { type Matrix4, type Object3D } from 'three'
import type { LabRoot, LabRoots, LabStand } from '../../../types/lab/land'
import { FALLEN, FELLED, GONE, STUMP } from './states'

// The trees, rocks and houses of the library as something to run into (ADR-0217): looked up by squares, with their real shapes, for the world of the scene.

/** By squares so wide they are looked up, as a share of the widest of them. */
const SQUARES = 2

/** `fell` lays one down the way something goes, in the units they stand in; `anew` has them drawn again. */
export function rootsOf<K extends string>(all: readonly LabStand<K>[], group: Object3D, whatOf: (kind: K) => LabRoot['what'] | null, trunk: number, anew: () => void, fell: (stand: LabStand<K>, i: number, goesX: number, goesZ: number) => void): LabRoots {
  let cells: Map<number, LabRoot[]> | null = null
  let [held, wide, widest] = ['', 1, 0]
  const key = (i: number, k: number) => i * 131072 + k
  const e = () => group.matrixWorld.elements
  /** The scale of what they stand in: a city is built in metres whatever the scene's unit is. */
  const unit = () => Math.hypot(e()[0]!, e()[1]!, e()[2]!) || 1
  function rootOf(stand: LabStand<K>, i: number, what: LabRoot['what']): LabRoot {
    const { matrices, state, far } = stand
    const at = i * 16
    const { min, max } = far.geometry.boundingBox!
    const across = Math.hypot(matrices[at]!, matrices[at + 2]!)
    const reach = what === 'tree' ? across * trunk : Math.max(across, Math.hypot(matrices[at + 8]!, matrices[at + 10]!)) * Math.hypot(Math.max(-min.x, max.x), Math.max(-min.z, max.z))
    const own = () => matrices[at + 5]! * (state[i] === FALLEN ? STUMP : 1)
    return {
      what, shape: far.geometry,
      get x() { return matrices[at + 12]! * unit() + e()[12]! },
      get y() { return matrices[at + 13]! * unit() + e()[13]! },
      get z() { return matrices[at + 14]! * unit() + e()[14]! },
      get reach() { return reach * unit() },
      get high() { return own() * max.y * unit() },
      get thick() { return across * trunk * unit() },
      get state() { return state[i]! },
      place(into: Matrix4) {
        into.fromArray(matrices, at)
        into.elements[5] = own()
        return into.premultiply(group.matrixWorld)
      },
      struck(goesX, goesZ) {
        const long = Math.hypot(goesX, goesZ)
        if (what === 'rock' || !(long > 0) || state[i] === GONE || state[i] === FELLED || state[i] === FALLEN) return
        state[i] = what === 'house' ? FALLEN : FELLED
        if (what === 'tree') fell(stand, i, goesX / long, goesZ / long)
        anew()
      },
    }
  }
  function sorted() {
    // They are planted anew where the scale of the scene turns out to be another.
    const now = all.map(({ count, matrices }) => `${count}:${matrices[12]}`).join()
    if (cells && now === held) return cells
    held = now
    cells = new Map()
    const roots: { root: LabRoot; x: number; z: number }[] = []
    widest = 0
    const s = unit()
    for (const stand of all) {
      const what = whatOf(stand.kind)
      if (!what) continue
      if (!stand.far.geometry.boundingBox) stand.far.geometry.computeBoundingBox()
      for (let i = 0; i < stand.count; i++) {
        const root = rootOf(stand, i, what)
        widest = Math.max(widest, root.reach / s)
        roots.push({ root, x: stand.matrices[i * 16 + 12]!, z: stand.matrices[i * 16 + 14]! })
      }
    }
    wide = Math.max(1e-6, widest * SQUARES)
    for (const { root, x, z } of roots) {
      const cell = key(Math.floor(x / wide), Math.floor(z / wide))
      const own = cells.get(cell)
      if (own) own.push(root)
      else cells.set(cell, [root])
    }
    return cells
  }
  return (x, z, far, to) => {
    group.updateWorldMatrix(true, false)
    const found = sorted()
    if (!found.size) return
    const s = unit()
    const [px, pz, room] = [(x - e()[12]!) / s, (z - e()[14]!) / s, far / s + widest]
    const first = Math.floor((pz - room) / wide)
    const last = Math.floor((pz + room) / wide)
    for (let i = Math.floor((px - room) / wide); i <= Math.floor((px + room) / wide); i++) for (let k = first; k <= last; k++) {
      for (const root of found.get(key(i, k)) ?? []) if (root.state !== GONE && root.state !== FELLED && Math.hypot(root.x - x, root.z - z) < far + root.reach) to(root)
    }
  }
}
