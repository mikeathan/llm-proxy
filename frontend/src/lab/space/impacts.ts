import { Box3, type Mesh, type Object3D, type Scene, Vector3, Vector4 } from 'three'
import type { LabImpact, LabStruck } from '../../types/labSpace'

// What strikes a world leaves a crater by its size and speed (ADR-0215). Nothing is asked of a page: whatever it moves into a world has struck it.

/** So many craters are drawn on one world; after that the oldest goes. */
export const MOST_IMPACTS = 8
/** So fast, in the radii of the world a second, something has struck it; slower it has landed. */
const LANDS = 0.15
/** Nothing smaller than so much of the world's radius is seen to mark it. */
const DUST = 0.004
/** The angular radius of a crater: at least, at most, and how many times the size of what struck at the speed of 1 radius a second. */
const [LEAST, MOST, DUG] = [0.04, 0.6, 1.6]
/** So long a new crater glows, in seconds. */
const GLOWS = 6

export const impactUniforms = (): LabStruck => ({ impacts: { value: Array.from({ length: MOST_IMPACTS }, () => new Vector4(0, 0, 0, 0)) }, impactHeat: { value: new Array<number>(MOST_IMPACTS).fill(0) } })

/** The crater something of `size` radius makes at `speed`, both in the radii of the world: its angular radius. */
export const craterOf = (size: number, speed: number) => Math.min(MOST, Math.max(LEAST, DUG * size * speed ** 0.44))

/** Watches all that moves in the scene for what goes into one of the worlds. */
export function impactsOn(scene: Scene, worlds: () => readonly LabImpact[]) {
  /** Where each thing was, how large it is, and which worlds it was inside of. */
  let seen = new WeakMap<Object3D, { at: Vector3; size: number; inside: Set<LabImpact> }>()
  const [at, centre, extent] = [new Vector3(), new Vector3(), new Vector3()]
  const next = new WeakMap<LabImpact, number>()

  function mark(world: LabImpact, where: Vector3, size: number, speed: number) {
    const i = next.get(world) ?? 0
    next.set(world, (i + 1) % MOST_IMPACTS)
    // Kept as the ball itself sees it, so that it turns with the world.
    const way = world.ball.worldToLocal(where.clone()).normalize()
    world.struck.impacts.value[i]!.set(way.x, way.y, way.z, craterOf(size / world.radius, speed / world.radius))
    world.struck.impactHeat.value[i] = 1
  }

  function look(thing: Object3D, dt: number) {
    const mesh = thing as Mesh
    if (mesh.isMesh) {
      at.setFromMatrixPosition(thing.matrixWorld)
      let was = seen.get(thing)
      const fresh = !was
      if (!was) seen.set(thing, (was = { at: at.clone(), size: new Box3().setFromObject(thing, false).getSize(extent).length() / (2 * Math.sqrt(3)), inside: new Set() }))
      for (const world of worlds()) {
        if (world.ball === thing) continue
        world.ball.getWorldPosition(centre)
        const within = at.distanceTo(centre) < world.radius + was.size / 2
        const speed = fresh || !(dt > 0) ? 0 : was.at.distanceTo(at) / dt
        if (within && !fresh && !was.inside.has(world) && was.size > world.radius * DUST && was.size < world.radius && speed > world.radius * LANDS) mark(world, at, was.size, speed)
        if (within) was.inside.add(world)
        else was.inside.delete(world)
      }
      was.at.copy(at)
    }
    for (const child of thing.children) if (!child.userData.backdrop && child.name !== 'clouds') look(child, dt)
  }

  return {
    step(dt: number) {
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
      }
    },
  }
}
