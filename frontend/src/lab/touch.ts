import { Box3, type InstancedMesh, type Mesh, type Object3D, Raycaster, type Vector2, Vector3 } from 'three'
import { ruinsOf } from './ruin'
import { isThere } from './zoom'
import type { LabFrameClock, LabSceneShares, LabStage, LabTouch, LabTouched, LabTouchKind } from '../types/lab'

// A tap on the picture of a stage (stageView.ts): the one who looks pushes, breaks or burns what is under the finger, and sees what the scene makes of it.
// Nothing is put into the scene: it is what is there already that answers, each by the part of the library it belongs to.

/** A thing larger than this, in metres, is ground or a whole town, and is not broken as one. */
const [HIGH, WIDE] = [16, 22]
/** How fast a push sends a thing, in metres a second, and how much of that goes up. */
const [PUSH, UP] = [7, 0.6]
/** How wide what a tap fells, sets alight or brings down is, and how hard water is struck, in metres. */
const [FELLS, SPLASH, FAST] = [2.5, 0.8, 6]
/** A ray is followed over land and city in steps of this many metres, and no farther than so many steps. */
const [STEP, STEPS] = [0.5, 40_000]

const done = (words: string): LabTouched => ({ done: true, words })
const no = (words: string): LabTouched => ({ done: false, words })

export function touchOf(stage: LabStage, clock = (globalThis as { labClock?: LabFrameClock }).labClock): (kind: LabTouchKind, at: Vector2) => LabTouched {
  const { scene, camera } = stage
  const shares = scene.userData as LabSceneShares
  const ray = new Raycaster()
  const metre = () => shares.metre ?? shares.land?.metre ?? 1
  /** What was tapped goes back with a Start again, also on a page whose own restart does not know of it. */
  const restores = new Set<() => void>()
  clock?.beforeRestart(() => { for (const run of restores) run() })

  /** The meshes of the scene that the ray meets; a backdrop is looked through unless it is water or grows there. */
  function meets(): LabTouch[] {
    const found: Mesh[] = []
    const visit = (o: Object3D) => {
      // What has been broken lies there: a tap goes through it.
      if (!o.visible || o.userData.rubble) return
      const { backdrop, water, grows } = o.userData
      // What is not drawn, such as a box a city is framed by, is not there to be touched.
      if ((o as Mesh).isMesh && (water || grows || (!backdrop && [(o as Mesh).material].flat().every(isThere)))) found.push(o as Mesh)
      o.children.forEach(visit)
    }
    visit(scene)
    const hits: { object: Object3D; distance: number; point: Vector3 }[] = []
    for (const mesh of found) {
      if (!mesh.userData.grows) { mesh.raycast(ray, hits as never); continue }
      // What grows lets rays through for the camera's sake (land/stands.ts), and its copies move as the eye does: looked for here, anew.
      const copies = mesh as InstancedMesh
      copies.boundingSphere = null
      Object.getPrototypeOf(copies).raycast.call(copies, ray, hits)
    }
    return hits.map(({ object, distance, point }): LabTouch => ({ on: object.userData.water ? 'water' : object.userData.grows ? 'growth' : 'object', away: distance, at: point, object }))
  }

  /** Where the ray first goes under what `top` says stands there. */
  function under(top: (x: number, z: number) => number): { at: Vector3; away: number } | null {
    const { origin, direction } = ray.ray
    const at = new Vector3()
    for (let i = 1; i < STEPS; i++) {
      const away = i * STEP * metre()
      at.copy(origin).addScaledVector(direction, away)
      const height = top(at.x, at.z)
      if (Number.isFinite(height) && at.y <= height) return { at, away }
    }
    return null
  }

  function nearest(): LabTouch | null {
    const all = meets()
    const seen = shares.world?.look?.(ray.ray.origin, ray.ray.direction)
    // The same thing is met as a mesh too: the world knows more of it, so it goes first by a little.
    if (seen?.thing) all.push({ on: 'thing', away: seen.away - STEP * metre(), at: ray.ray.at(seen.away, new Vector3()), thing: seen.thing })
    const { city, land } = shares
    const house = city && under((x, z) => city.topAt(x, z))
    if (house) all.push({ on: 'city', ...house })
    const ground = !city && land && under((x, z) => land.heightAt(x, z))
    if (ground) all.push({ on: 'land', ...ground })
    return all.sort((a, b) => a.away - b.away)[0] ?? null
  }

  /** The whole thing a mesh is a part of: the widest group round it that is still of a building's size. */
  function whole(part: Object3D): Object3D | null {
    const size = new Box3()
    const fits = (o: Object3D) => {
      if (o.userData.backdrop || size.setFromObject(o).isEmpty()) return false
      const m = metre()
      return size.max.y - size.min.y <= HIGH * m && Math.max(size.max.x - size.min.x, size.max.z - size.min.z) <= WIDE * m
    }
    if (!fits(part)) return null
    let thing = part
    while (thing.parent && thing.parent !== scene && fits(thing.parent)) thing = thing.parent
    return thing
  }

  function onThing(kind: LabTouchKind, hit: LabTouch): LabTouched {
    const thing = hit.thing!
    const world = shares.world!
    if (kind === 'burn') return world.light!(thing) ? done('Set alight') : no('That does not burn')
    if (kind === 'break') {
      // What is built of parts comes apart into them, and is put back as they are (ruin.ts).
      restores.add(ruinsOf(stage).reset)
      return world.smash!(thing) ? done('Broken') : no('That does not break')
    }
    if (thing.fixed) return no('That is fixed in place: try Break')
    const speed = ray.ray.direction.clone().setY(0).setLength(PUSH * metre()).setY(PUSH * UP * metre())
    thing.kick(speed, hit.at)
    return done('Pushed')
  }

  function growing(kind: LabTouchKind, { at }: LabTouch): LabTouched {
    const land = shares.land
    if (land) restores.add(land.reset ?? (() => {}))
    if (kind === 'burn') {
      if (!land?.ignite) return no('That does not burn')
      return land.ignite(at.x, at.z) === false ? no('Nothing there to burn') : done('Set alight')
    }
    if (!land?.fell) return no('Nothing to break there')
    land.fell(at.x, at.z, FELLS * metre(), ray.ray.direction.x, ray.ray.direction.z)
    return done('Knocked over')
  }

  const answers: Record<LabTouch['on'], (kind: LabTouchKind, hit: LabTouch) => LabTouched> = {
    thing: onThing,
    growth: growing,
    land: (kind, hit) => (kind === 'burn' ? growing(kind, hit) : no('That is the ground')),
    water: (kind, { at }) => {
      if (kind === 'burn') return no('Water does not burn')
      if (!shares.splash) return no('That water lies still')
      shares.splash({ x: at.x, y: at.y, z: at.z, speed: FAST * metre(), radius: SPLASH * metre() })
      return done('Splash')
    },
    city: (kind, { at }) => {
      const city = shares.city!
      if (kind === 'push') return no('That does not move: try Break')
      if (!city.tap(at.x, at.z, kind === 'burn')) return no('No house there')
      restores.add(city.reset)
      return done(kind === 'burn' ? 'Set alight' : 'Broken')
    },
    object: (kind, hit) => {
      // On a land, what stands on it burns with the ground it stands on.
      if (kind === 'burn') return shares.land ? growing(kind, hit) : no('That does not burn')
      const thing = whole(hit.object!)
      if (!thing) return no('That is the ground')
      if (kind === 'push') return no('That cannot be pushed: try Break')
      const ruins = ruinsOf(stage)
      restores.add(ruins.reset)
      return ruins.knock(thing, ray.ray.direction) ? done('Broken') : no('There is no room for more rubble')
    },
  }

  return (kind, at) => {
    camera.updateMatrixWorld()
    scene.updateMatrixWorld()
    ray.setFromCamera(at, camera)
    ray.camera = camera
    const hit = nearest()
    return hit ? answers[hit.on](kind, hit) : no('Nothing there')
  }
}
