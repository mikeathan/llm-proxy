import { BoxGeometry, Group, type InstancedMesh, Matrix4, Mesh, MeshStandardMaterial, type Object3D, Raycaster, ShaderMaterial, Vector2, Vector3 } from 'three'
import { ruinsOf } from '../events/ruin'
import { wholeOf } from '../field/whole'
import { singlesOf } from './single'
import { isThere } from '../camera/zoom'
import type { LabStanding } from '../../types/lab/land'
import type { LabFrameClock, LabSceneShares, LabStage, LabTouch, LabTouched, LabTouching, LabTouchKind } from '../../types/lab'

// A tap on the picture of a stage (stageView.ts): the one who looks pushes, breaks or burns what is under the finger, and sees what the scene makes of it.
// Nothing is put into the scene: it is what is there already that answers, each by the part of the library it belongs to.

/** How fast a push sends a thing, in metres a second, and how much of that goes up. */
const [PUSH, UP] = [7, 0.6]
/** How wide what a tap fells, sets alight or brings down is, and how hard water is struck, in metres. */
const [FELLS, SPLASH, FAST] = [2.5, 0.8, 6]
/** A tap that misses a small thing that moves by so much of the picture's half height still takes it. */
const NEAR = 0.06
const AROUND = [[1, 0], [-1, 0], [0, 1], [0, -1], [0.7, 0.7], [-0.7, 0.7], [0.7, -0.7], [-0.7, -0.7]] as const
/** A ray is followed over land and city in steps of this many metres, longer ones farther off by so much of the way, and no farther than so many metres: a tap
 *  at the sky in steps of one length asked the land forty thousand times. */
const [STEP, STRIDE, FARTHEST] = [0.5, 0.002, 20_000]
/** So many times the step that went under the ground is halved, to find where. */
const HALVES = 6

const drawnByShader = (mesh: Mesh) => [mesh.material].flat().some((m) => m instanceof ShaderMaterial)
const done = (words: string): LabTouched => ({ done: true, words })
const no = (words: string): LabTouched => ({ done: false, words })

export function touchOf(stage: LabStage, clock = (globalThis as { labClock?: LabFrameClock }).labClock): LabTouching {
  const { scene, camera } = stage
  const shares = scene.userData as LabSceneShares
  const ray = new Raycaster()
  const metre = () => shares.metre ?? shares.land?.metre ?? 1
  /** What was tapped goes back with a Start again, also on a page whose own restart does not know of it. */
  const restores = new Set<() => void>()
  clock?.beforeRestart(() => { for (const run of restores) run() })
  let singles: ReturnType<typeof singlesOf> | null = null
  /** Made at the first tap that needs it: it has to step after the page has put its things in their places. */
  const single = () => {
    singles ??= singlesOf(stage, metre)
    restores.add(singles.reset)
    return singles
  }

  /** The meshes of the scene that the ray meets; a backdrop is looked through unless it is water or grows there, or `all` are asked for: then only what a shader draws is, such as a sky. `only` leaves out others. */
  function meets(all: boolean, only: (o: Object3D) => boolean = () => true): LabTouch[] {
    const found: Mesh[] = []
    const visit = (o: Object3D) => {
      // What has been broken lies there: a tap goes through it.
      if (!o.visible || o.userData.rubble) return
      const { backdrop, water, grows } = o.userData
      // What is not drawn, such as a box a city is framed by, is not there to be touched.
      if ((o as Mesh).isMesh && (water || grows || ((!backdrop || (all && !drawnByShader(o as Mesh))) && [(o as Mesh).material].flat().every(isThere))) && only(o)) found.push(o as Mesh)
      o.children.forEach(visit)
    }
    visit(scene)
    const hits: { object: Object3D; distance: number; point: Vector3; instanceId?: number }[] = []
    for (const mesh of found) {
      if (!mesh.userData.grows) { mesh.raycast(ray, hits as never); continue }
      // What grows lets rays through for the camera's sake (land/stands.ts), and its copies move as the eye does: looked for here, anew.
      const copies = mesh as InstancedMesh
      copies.boundingSphere = null
      Object.getPrototypeOf(copies).raycast.call(copies, ray, hits)
    }
    return hits.map(({ object, distance, point, instanceId }): LabTouch => ({ on: object.userData.water ? 'water' : object.userData.grows ? 'growth' : 'object', away: distance, at: point, object, ...(instanceId === undefined ? {} : { index: instanceId }), ...rootOf(object, instanceId) }))
  }

  /** Where the copy that was met stands: its foot, not where its crown or roof was touched. */
  function rootOf(object: Object3D, i: number | undefined): { root?: { x: number; z: number } } {
    if (!object.userData.grows || i === undefined) return {}
    const m = new Matrix4()
    ;(object as InstancedMesh).getMatrixAt(i, m)
    return { root: { x: m.elements[12]!, z: m.elements[14]! } }
  }

  const floats = (o: Object3D | undefined): boolean => !!o && (!!o.userData.afloat || floats(o.parent ?? undefined))
  const loose = (hit: LabTouch) => (hit.on === 'thing' && !hit.thing!.fixed) || (hit.on === 'object' && floats(hit.object))

  /** A finger is not so fine as to hit what drifts past: where a tap meets only ground or water, what floats or lies loose close by is taken. */
  function close(at: Vector2, all = false): LabTouch | null {
    const hit = nearest(all)
    if (hit && hit.on !== 'water' && hit.on !== 'land') return hit
    for (const [x, y] of AROUND) {
      ray.setFromCamera(new Vector2(at.x + (x * NEAR) / camera.aspect, at.y + y * NEAR), camera)
      // Whether anything loose is there at all is soon known; only then is it asked what stands before it.
      if (!thingSeen() && !meets(false, floats).length) continue
      const other = nearest()
      if (other && loose(other)) return other
    }
    ray.setFromCamera(at, camera)
    return hit
  }

  /** Where the ray first goes under what `top` says stands there, no farther than `most`: what is met before that hides it. */
  function under(top: (x: number, z: number) => number, most: number): { at: Vector3; away: number } | null {
    const at = new Vector3()
    const isUnder = (away: number) => {
      ray.ray.at(away, at)
      const height = top(at.x, at.z)
      return Number.isFinite(height) && at.y <= height
    }
    const step = STEP * metre()
    const far = Math.min(most, FARTHEST * metre())
    for (let [last, away] = [0, step]; away <= far; [last, away] = [away, away + Math.max(step, away * STRIDE)]) {
      if (!isUnder(away)) continue
      for (let i = 0; i < HALVES && away - last > step / 2; i++) {
        const half = (last + away) / 2
        if (isUnder(half)) away = half
        else last = half
      }
      return { at: ray.ray.at(away, new Vector3()), away }
    }
    return null
  }

  const thingSeen = () => shares.world?.look?.(ray.ray.origin, ray.ray.direction)

  function nearest(everything = false): LabTouch | null {
    const all = meets(everything)
    const seen = thingSeen()
    // The same thing is met as a mesh too: the world knows more of it, so it goes first by a little.
    if (seen?.thing) all.push({ on: 'thing', away: seen.away - STEP * metre(), at: ray.ray.at(seen.away, new Vector3()), thing: seen.thing })
    const { city, land } = shares
    const most = Math.min(Infinity, ...all.map(({ away }) => away))
    const house = city && under((x, z) => city.topAt(x, z), most)
    if (house) all.push({ on: 'city', ...house })
    const ground = !city && land && under((x, z) => land.heightAt(x, z), most)
    if (ground) all.push({ on: 'land', ...ground })
    return all.sort((a, b) => a.away - b.away)[0] ?? null
  }

  /** The whole thing a mesh is a part of. */
  const whole = (part: Object3D) => wholeOf(scene, part, metre())

  function onThing(kind: LabTouchKind, hit: LabTouch): LabTouched {
    const thing = hit.thing!
    const world = shares.world!
    if (kind === 'burn') {
      if (world.light!(thing)) return done('Set alight')
      // What is wet takes no flame of its own: whoever taps it holds one to it.
      if (thing.material !== 'wood' || !thing.mesh) return no('That does not burn')
      return single().burn(thing.mesh) ? done('Set alight') : no('That has burnt already')
    }
    if (kind === 'break') {
      // What is built of parts comes apart into them, and is put back as they are (ruin.ts).
      restores.add(ruinsOf(stage).reset)
      return world.smash!(thing, hit.at) ? done('Broken') : no('That does not break')
    }
    if (thing.fixed) return no('That is fixed in place: try Break')
    const speed = ray.ray.direction.clone().setY(0).setLength(PUSH * metre()).setY(PUSH * UP * metre())
    thing.kick(speed, hit.at)
    return done('Pushed')
  }

  /** One tree or house of the land, by itself. */
  function onStanding(kind: LabTouchKind, one: LabStanding): LabTouched {
    const land = shares.land!
    if (one.what === 'rock') return no('That is a rock')
    if (!one.whole) return no(one.what === 'house' ? 'That house is down already' : 'That tree is down or burnt already')
    restores.add(land.reset ?? (() => {}))
    if (kind === 'burn') {
      // Where the grid of the fire reaches, it spreads from here.
      land.ignite?.(one.at.x, one.at.z)
      single().flames((out) => out.copy(one.at).setY(one.at.y + one.high * 0.55), one.wide, () => one.end())
      return done('Set alight')
    }
    if (one.what === 'house') return kind === 'push' ? no('A house does not move: try Break') : breakHouse(one)
    one.fell(ray.ray.direction.x, ray.ray.direction.z)
    return done('Knocked over')
  }

  /** What is left of a house stays, and its walls and roof come apart into rubble. */
  function breakHouse(one: LabStanding): LabTouched {
    const ruins = ruinsOf(stage)
    restores.add(ruins.reset)
    const walls = new Mesh(new BoxGeometry(one.wide * 0.8, one.high * 0.6, one.wide * 0.6), new MeshStandardMaterial({ color: one.color, roughness: 0.9 }))
    const roof = new Mesh(new BoxGeometry(one.wide * 0.85, one.high * 0.15, one.wide * 0.65), new MeshStandardMaterial({ color: '#8a4c38', roughness: 0.9 }))
    walls.position.copy(one.at).y += one.high * 0.3
    roof.position.copy(one.at).y += one.high * 0.68
    const house = new Group()
    house.add(walls, roof)
    house.updateMatrixWorld(true)
    ruins.knock(house, ray.ray.direction)
    one.end()
    return done('Broken')
  }

  function growing(kind: LabTouchKind, { at, root }: LabTouch): LabTouched {
    const land = shares.land
    const one = root && land?.one?.(root.x, root.z)
    if (one && one.what !== 'tuft') return onStanding(kind, one)
    if (land) restores.add(land.reset ?? (() => {}))
    if (kind === 'burn') {
      if (!land?.ignite) return no('That does not burn')
      return land.ignite(at.x, at.z) === false ? no('Nothing there to burn') : done('Set alight')
    }
    if (!land?.fell || land.fell(at.x, at.z, FELLS * metre(), ray.ray.direction.x, ray.ray.direction.z) === 0) return no('Nothing to break there')
    return done('Knocked over')
  }

  /** What rides the water: pushed and set alight where it is, or broken into what floats on. */
  function onAfloat(kind: LabTouchKind, thing: Object3D): LabTouched {
    if (kind === 'burn') return single().burn(thing) ? done('Set alight') : no('That has burnt already')
    if (kind === 'push') {
      single().push(thing, ray.ray.direction)
      return done('Pushed')
    }
    const ruins = ruinsOf(stage)
    restores.add(ruins.reset)
    return ruins.knock(thing, ray.ray.direction) ? done('Broken') : no('There is no room for more rubble')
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
      if (floats(hit.object)) return onAfloat(kind, whole(hit.object!) ?? hit.object!)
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

  const find = (at: Vector2, all?: boolean) => {
    camera.updateMatrixWorld()
    scene.updateMatrixWorld()
    ray.setFromCamera(at, camera)
    ray.camera = camera
    return close(at, all)
  }
  return Object.assign((kind: LabTouchKind, at: Vector2) => {
    const hit = find(at)
    return hit ? answers[hit.on](kind, hit) : no('Nothing there')
  }, { find })
}
