import { Box3, type Mesh, type Object3D, type Scene, Vector3, Vector4 } from 'three'
import type { LabImpact, LabStruck } from '../../types/lab/space'

// What strikes a world leaves a crater by its size and speed (ADR-0215). Nothing is asked of a page: whatever it moves into a world has struck it.

/** So many craters are drawn on one world; after that the oldest goes. */
export const MOST_IMPACTS = 8
/** So fast, in the radii of the world a second, something has struck it; slower it has landed. */
const LANDS = 0.15
/** Nothing smaller than so much of the world's radius is seen to mark it. */
const DUST = 0.004
/** The angular radius of a crater: at least, at most, and how many times the size of what struck at the speed of 1 radius a second. */
const [LEAST, MOST, DUG] = [0.04, 0.6, 1.6]
/** So many times as far as it reached, a thing has to be to strike again. */
const CLEAR = 1.2
/** So long a new crater glows, in seconds. */
const GLOWS = 6

export const impactUniforms = (): LabStruck => ({ impacts: { value: Array.from({ length: MOST_IMPACTS }, () => new Vector4(0, 0, 0, 0)) }, impactHeat: { value: new Array<number>(MOST_IMPACTS).fill(0) }, impactCount: { value: 0 } })

/** The crater something of `size` radius makes at `speed`, both in the radii of the world: its angular radius. */
export const craterOf = (size: number, speed: number) => Math.min(MOST, Math.max(LEAST, DUG * size * speed ** 0.44))

/** Watches all that moves in the scene for what goes into one of the worlds. A page often takes away what has struck, in the very step it arrives, so it is
 *  told from where it is about to be. */
export function impactsOn(scene: Scene, worlds: () => readonly LabImpact[]) {
  /** How large each thing is and, for each world, where it was seen from the world's middle and whether it has struck or is inside. */
  let seen = new WeakMap<Object3D, { size: number; by: Map<LabImpact, { from: Vector3; in: boolean }> }>()
  const [at, centre, extent, from, ahead] = [new Vector3(), new Vector3(), new Vector3(), new Vector3(), new Vector3()]
  const next = new WeakMap<LabImpact, number>()

  function mark(world: LabImpact, where: Vector3, size: number, speed: number) {
    const i = next.get(world) ?? 0
    next.set(world, (i + 1) % MOST_IMPACTS)
    // Kept as the ball itself sees it, so that it turns with the world.
    const way = world.ball.worldToLocal(where.clone()).normalize()
    world.struck.impacts.value[i]!.set(way.x, way.y, way.z, craterOf(size / world.radius, speed / world.radius))
    world.struck.impactHeat.value[i] = 1
    world.struck.impactCount.value = Math.max(world.struck.impactCount.value, i + 1)
  }

  function meets(size: number, was: Map<LabImpact, { from: Vector3; in: boolean }>, world: LabImpact, dt: number) {
    // As the world sees it: a world that goes round carries what has landed on it, and runs into what stands still.
    from.copy(at).sub(world.ball.getWorldPosition(centre))
    const reach = world.radius + size / 2
    const last = was.get(world)
    if (!last) return void was.set(world, { from: from.clone(), in: from.length() < reach })
    const speed = dt > 0 ? last.from.distanceTo(from) / dt : 0
    ahead.copy(from).multiplyScalar(2).sub(last.from)
    const strikes = speed > world.radius * LANDS && (from.length() < reach || (ahead.length() < reach && from.length() < last.from.length()))
    if (strikes && !last.in && size > world.radius * DUST && size < world.radius) mark(world, from.length() < reach ? at : ahead.add(centre), size, speed)
    // Until it is well clear again, it is the same blow.
    last.in = from.length() < reach || (last.in && from.length() < reach * CLEAR) || strikes
    last.from.copy(from)
  }

  function look(thing: Object3D, dt: number) {
    if (!thing.visible) return
    if ((thing as Mesh).isMesh) {
      at.setFromMatrixPosition(thing.matrixWorld)
      let was = seen.get(thing)
      if (!was) seen.set(thing, (was = { size: new Box3().setFromObject(thing, false).getSize(extent).length() / Math.sqrt(3), by: new Map() }))
      for (const world of worlds()) if (world.ball !== thing) meets(was.size, was.by, world, dt)
    }
    for (const child of thing.children) if (!child.userData.backdrop && child.name !== 'clouds') look(child, dt)
  }

  return {
    step(dt: number) {
      if (!worlds().length) return
      for (const w of worlds()) for (let i = 0; i < MOST_IMPACTS; i++) w.struck.impactHeat.value[i] = Math.max(0, w.struck.impactHeat.value[i]! - dt / GLOWS)
      scene.updateMatrixWorld()
      for (const child of scene.children) if (!child.userData.backdrop) look(child, dt)
    },
    reset() {
      seen = new WeakMap()
      for (const w of worlds()) {
        next.delete(w)
        for (const v of w.struck.impacts.value) v.set(0, 0, 0, 0)
        w.struck.impactHeat.value.fill(0)
        w.struck.impactCount.value = 0
      }
    },
  }
}
