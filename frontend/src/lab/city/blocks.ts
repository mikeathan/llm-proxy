import { Group, Mesh, Sphere, Vector3 } from 'three'
import type { CityFoot } from '../../types/lab/hills'
import type { CityLooks, CitySolid } from '../../types/lab/city'
import { farOf, shapeOf } from './shapes'

// The buildings of a city in squares of the ground, as game engines draw a large world (ADR-0210): a square outside the view is not drawn at all, one far off is
// drawn with a plain box for each building, and the full walls and roofs of a square are made only when the camera first comes near it. So a city can be wide
// without costing more than what is seen of it.

/** How many metres across a square is. */
const SQUARE = 260
/** Full walls of so many squares are made in one picture while the view moves: all of those it comes to at once held the picture up. */
const AT_A_TIME = 2
/** As near as this, in metres from the camera to the edge of a square, its buildings are drawn in full. */
export const NEAR = { full: 750, few: 450 }
/** `feet`: where each house stands on its hill. Their points know nothing of it, so what is drawn and how far off it is goes by spheres made here. */
export function blocksOf(solids: readonly CitySolid[], looks: CityLooks, near: number, feet?: readonly CityFoot[]) {
  const group = new Group()
  const squares = new Map<string, number[]>()
  solids.forEach((s, i) => {
    const key = `${Math.floor(s.x / SQUARE)},${Math.floor(s.z / SQUARE)}`
    if (!squares.has(key)) squares.set(key, [])
    squares.get(key)!.push(i)
  })
  const meshOf = (own: number[], bare: boolean) => {
    const mesh = new Mesh(shapeOf(own.map((i) => (bare ? farOf(solids[i]!) : solids[i]!)), (i) => own[i]!, bare), looks.walls)
    if (feet) {
      mesh.geometry.computeBoundingBox()
      const box = mesh.geometry.boundingBox!
      box.min.y += Math.min(...own.map((i) => feet[i]!.lift - feet[i]!.skirt))
      box.max.y += Math.max(...own.map((i) => feet[i]!.lift))
      mesh.geometry.boundingSphere = box.getBoundingSphere(new Sphere())
    }
    mesh.customDepthMaterial = looks.shadow
    mesh.castShadow = mesh.receiveShadow = true
    mesh.userData = { shadowed: true, backdrop: true, low: looks.low }
    group.add(mesh)
    return mesh
  }
  const blocks = [...squares.values()].map((own) => {
    const far = meshOf(own, true)
    if (!feet) far.geometry.computeBoundingSphere()
    return { own, far, full: null as Mesh | null, around: far.geometry.boundingSphere ?? new Sphere() }
  })
  const seen = new Vector3().setScalar(NaN)
  const off = (block: (typeof blocks)[number], eye: Vector3) => eye.distanceTo(block.around.center) - block.around.radius
  return {
    group,
    /** Sets what each square is drawn with, for a camera at this place in the city's own metres. */
    sort(eye: Vector3) {
      // A view that stands gets all of it at once: a page opens standing still, and what was left for the next picture stayed a box.
      const stands = Number.isNaN(seen.x) || seen.equals(eye)
      seen.copy(eye)
      const wanted = blocks.filter((block) => !block.full && off(block, eye) < near).sort((a, b) => off(a, eye) - off(b, eye))
      for (const block of stands ? wanted : wanted.slice(0, AT_A_TIME)) block.full = meshOf(block.own, false)
      for (const block of blocks) {
        const full = off(block, eye) < near && !!block.full
        if (block.full) block.full.visible = full
        block.far.visible = !full
      }
    },
  }
}
