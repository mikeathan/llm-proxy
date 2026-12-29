import { Group, Mesh, Sphere, Vector3 } from 'three'
import type { CityLooks, CitySolid } from '../../types/labCity'
import { farOf, shapeOf } from './shapes'

// The buildings of a city in squares of the ground, as game engines draw a large world (ADR-0210): a square outside the view is not drawn at all, one far off is
// drawn with a plain box for each building, and the full walls and roofs of a square are made only when the camera first comes near it. So a city can be wide
// without costing more than what is seen of it.

/** How many metres across a square is. */
const SQUARE = 260
/** As near as this, in metres from the camera to the edge of a square, its buildings are drawn in full. */
export const NEAR = { full: 750, few: 450 }
export function blocksOf(solids: readonly CitySolid[], looks: CityLooks, near: number) {
  const group = new Group()
  const squares = new Map<string, number[]>()
  solids.forEach((s, i) => {
    const key = `${Math.floor(s.x / SQUARE)},${Math.floor(s.z / SQUARE)}`
    if (!squares.has(key)) squares.set(key, [])
    squares.get(key)!.push(i)
  })
  const meshOf = (own: number[], bare: boolean) => {
    const mesh = new Mesh(shapeOf(own.map((i) => (bare ? farOf(solids[i]!) : solids[i]!)), (i) => own[i]!, bare), looks.walls)
    mesh.customDepthMaterial = looks.shadow
    mesh.castShadow = mesh.receiveShadow = true
    mesh.userData = { shadowed: true, backdrop: true, low: looks.low }
    group.add(mesh)
    return mesh
  }
  const blocks = [...squares.values()].map((own) => {
    const far = meshOf(own, true)
    far.geometry.computeBoundingSphere()
    return { own, far, full: null as Mesh | null, around: far.geometry.boundingSphere ?? new Sphere() }
  })
  return {
    group,
    /** Sets what each square is drawn with, for a camera at this place in the city's own metres. */
    sort(eye: Vector3) {
      for (const block of blocks) {
        const close = eye.distanceTo(block.around.center) - block.around.radius < near
        // All at once: a page opens standing still, and what was left for the next picture stayed a box.
        if (close) block.full ??= meshOf(block.own, false)
        const full = close && !!block.full
        if (block.full) block.full.visible = full
        block.far.visible = !full
      }
    },
  }
}
