import { Box3, type Material, type Mesh, type Object3D, type PerspectiveCamera, type Scene, Vector3 } from 'three'
import { isBackdrop } from './framing'
import { topsOf } from './groundIndex'
import type { LabSceneShares } from '../../types/lab'

// What the camera of a stage cannot go through (ADR-0199): the ground and the water. From under them a scene is seen to be a sheet. It is lifted just over
// them before each picture, whatever moved it (the owner's hand, a flight, the page's own code, a wave that comes by), and goes on looking at the same thing.
// The parts of the library say how high theirs are; of a page that made its own ground, that is found.

interface Eye { scene: Scene; camera: PerspectiveCamera; controls: { target: Vector3 } }

/** How far over the ground it stays, by how far off what it looks at is, and at the least. */
const CLEAR = 0.015
const LEAST = 1e-3
/** A camera taken hold of again under the ground comes up as high over it as it was below, and at the least by this share of its distance: just out, it would look into the grass. */
const COMES_UP = 0.4
/** Beside it, so many times as far: the foot of a steep slope would else come into the picture from the side. */
const BESIDE = [[0, 0], [2, 0], [-2, 0], [0, 2], [0, -2]] as const
/** What makes a page's own thing its ground: its share of the scene's width, how thick it is for that, and how much of the scene may lie below it. */
const WIDE = 0.7
const THIN = 0.3
const BELOW = 0.08
/** Towards the middle of a ground from beside its edge, until something is there: a round one has no corners. */
const INWARD = [0.999, 0.7, 0.4, 0]
/** The points of the line to what is looked at that a ridge is looked for at, not the ones next to it, and how high at most it climbs over one, by its distance. */
const SIGHT = 40
const NEXT_TO = 0.15
const CLIMBS = 1.5

/** The widest level thing with the scene standing on it and the camera above it; null where there is none. `may` says of a thing whether it could be one. */
export function ownGround(scene: Scene, eye: Vector3, may: (mesh: Mesh) => boolean = () => true): Mesh | null {
  scene.updateMatrixWorld()
  const all = new Box3()
  const found: { mesh: Mesh; box: Box3 }[] = []
  scene.traverseVisible((o: Object3D) => {
    const mesh = o as Mesh
    if (!mesh.isMesh || !mesh.geometry?.attributes?.position || isBackdrop(o)) return
    const box = new Box3().setFromObject(mesh)
    if (box.isEmpty() || !Number.isFinite(box.min.length() + box.max.length())) return
    all.union(box)
    if (([mesh.material].flat() as Material[]).every((m) => m.visible) && may(mesh)) found.push({ mesh, box })
  })
  const wide = Math.min(all.max.x - all.min.x, all.max.z - all.min.z)
  const isGround = ({ box }: { box: Box3 }) => {
    const [x, y, z] = [box.max.x - box.min.x, box.max.y - box.min.y, box.max.z - box.min.z]
    return x >= WIDE * (all.max.x - all.min.x) && z >= WIDE * (all.max.z - all.min.z) && y <= THIN * Math.min(x, z)
      && box.min.y - all.min.y <= BELOW * wide && all.max.y > box.max.y && eye.y > box.min.y
  }
  // The highest of them: a sea that a page drew lies over its bed.
  return found.filter(isGround).sort((a, b) => b.box.max.y - a.box.max.y)[0]?.mesh ?? null
}

export function floorOf({ scene, camera, controls }: Eye, free = false) {
  const shares = scene.userData as LabSceneShares
  const topOf = topsOf()
  const [box, middle] = [new Box3(), new Vector3()]
  /** Looked for at the first picture, when the page has put its things in place. */
  let own: Mesh | null | undefined
  /** How many things the scene had then: a page may make its ground later, or anew. */
  let things = 0
  let looked = { x: NaN, z: NaN, top: null as number | null }
  const knows = () => !!(shares.land || shares.city || shares.water || shares.sea || shares.liquids?.length)

  const shared = (x: number, z: number): number | null => {
    const water = shares.water?.(x, z) ?? shares.sea?.(x, z)
    const tops = [shares.land?.heightAt(x, z), shares.city?.ground.heightAt(x, z), water && water.depth > 0 ? water.top : undefined]
    for (const liquid of shares.liquids ?? []) {
      const thick = liquid(x, z)
      if (thick && thick.depth > 0) tops.push(thick.top)
    }
    const known = tops.filter((v): v is number => typeof v === 'number' && Number.isFinite(v))
    return known.length ? Math.max(...known) : null
  }
  const ofPage = (x: number, z: number): number | null => {
    if (!own?.visible) return null
    if (looked.x === x && looked.z === z) return looked.top
    box.setFromObject(own)
    box.getCenter(middle)
    let top: number | null = null
    for (const part of INWARD) {
      top = topOf(own, middle.x + (Math.max(box.min.x, Math.min(box.max.x, x)) - middle.x) * part, middle.z + (Math.max(box.min.z, Math.min(box.max.z, z)) - middle.z) * part)
      if (top !== null) break
    }
    looked = { x, z, top }
    return top
  }
  /** The top of the ground or the water at a place, null where there is neither. */
  const surfaceAt = (x: number, z: number): number | null => {
    if (knows()) return shared(x, z)
    if (own === undefined || (own ? !own.parent : things !== scene.children.length)) {
      own = ownGround(scene, camera.position)
      things = scene.children.length
    }
    return ofPage(x, z)
  }
  /** The same as far as it holds the camera. */
  const topAt = (x: number, z: number) => (floor.free ? null : surfaceAt(x, z))
  const floor = {
    /** Nothing holds the camera: the owner's switch (stageView.ts), or a page that is meant to be seen from below. */
    free,
    topAt,
    surfaceAt,
    /** How high the camera stands over what is under it, or over 0 where nothing is. */
    height: () => camera.position.y - (topAt(camera.position.x, camera.position.z) ?? 0),
    /** Sets the camera free, or takes hold of it again: it and what it looks at then come out of the ground. */
    setFree(on: boolean) {
      floor.free = on
      if (on) return
      const { position: at } = camera
      const off = at.distanceTo(controls.target)
      const [under, below] = [topAt(controls.target.x, controls.target.z), topAt(at.x, at.z)]
      if (below === null || at.y >= below) return
      if (under !== null) controls.target.y = Math.max(controls.target.y, under)
      at.y = below + Math.max(below - at.y, off * COMES_UP)
      camera.lookAt(controls.target)
    },
    /** For the view a scene opens on: climbs until no ridge stands before what it looks at. */
    seeOver() {
      const { position: at } = camera
      const { target } = controls
      const foot = Math.max(target.y, topAt(target.x, target.z) ?? -Infinity)
      let y = at.y
      for (let i = Math.ceil(SIGHT * NEXT_TO); i <= SIGHT; i++) {
        const t = i / SIGHT
        const top = topAt(target.x + (at.x - target.x) * t, target.z + (at.z - target.z) * t)
        if (top !== null) y = Math.max(y, foot + (top - foot) / t)
      }
      y = Math.min(y, Math.max(at.y, foot + at.distanceTo(target) * CLIMBS))
      if (y === at.y) return
      at.y = y
      camera.lookAt(target)
    },
    /** Lifts the camera over the ground; says whether it had to. */
    keep(): boolean {
      // What a page drew itself may have moved since the last picture.
      looked.x = NaN
      const { position: at } = camera
      const clear = Math.max(LEAST, at.distanceTo(controls.target) * CLEAR)
      let top = -Infinity
      for (const [a, b] of knows() ? BESIDE : BESIDE.slice(0, 1)) top = Math.max(top, topAt(at.x + a * clear, at.z + b * clear) ?? -Infinity)
      if (!(at.y < top + clear)) return false
      at.y = top + clear
      camera.lookAt(controls.target)
      return true
    },
  }
  return floor
}
