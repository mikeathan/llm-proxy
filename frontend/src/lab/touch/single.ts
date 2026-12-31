import { Box3, Color, type Material, type Mesh, type Object3D, Vector3 } from 'three'
import { solidsOf } from '../field/solids'
import type { LabPuff, LabSceneShares, LabSingles, LabStage } from '../../types/lab'

// What a tap does to one thing that the page or the land moves and draws itself (lab/touch/touch.ts): flames on it wherever it goes, and a push that stays with it
// though the page puts it in its place anew at every step.

/** How long one thing burns, in seconds, and how often its flames are drawn. */
const [BURNS, EVERY] = [9, 0.12]
/** How fast a push sends what floats, in metres a second, and how quickly that dies away, a second. */
const [PUSH, DRAG] = [5, 1.1]
/** Slower than this it lies still, in metres a second. */
const STILL = 0.01
/** What is left of the brightness of what has burnt. */
const CHARRED = 0.18

interface Cloud { emit(puff: LabPuff): void; clear(): void }
type Particles = (stage: LabStage, options: { kind: string; max: number }) => Cloud
interface Fire { at(out: Vector3): Vector3; wide: number; left: number; end?: (() => void) | undefined }
interface Shove { speed: Vector3; off: Vector3; wrote: Vector3; /** Half its width, how far its bottom lies under its middle, and its height. */ room: number; under: number; tall: number }

export function singlesOf(stage: LabStage, metre: () => number): LabSingles {
  const fires: Fire[] = []
  const shoves = new Map<Object3D, Shove>()
  let clouds: { fire: Cloud; smoke: Cloud } | null = null
  let undo: (() => void)[] = []
  let since = 0
  const at = new Vector3()

  function draw() {
    const { particles } = (globalThis as { fx?: { particles?: Particles } }).fx ?? {}
    if (!particles) return
    clouds ??= { fire: particles(stage, { kind: 'fire', max: 700 }), smoke: particles(stage, { kind: 'smoke', max: 300 }) }
    for (const { at: where, wide } of fires) {
      where(at)
      clouds.fire.emit({ position: at, count: 2, spread: wide * 0.3, size: wide * 0.22, grow: -0.4, velocity: [0, wide * 0.5, 0], scatter: wide * 0.12, life: 0.7, color: Math.random() < 0.6 ? '#ff5a10' : '#ff9a20', opacity: 0.55, heat: 0.5 })
      if (Math.random() < 0.25) clouds.smoke.emit({ position: at.setY(at.y + wide * 0.5), count: 1, spread: wide * 0.2, size: wide * 0.25, grow: 2, velocity: [0, wide * 0.7, 0], life: 3.5, color: '#55504b', opacity: 0.25 })
    }
  }

  function burning(dt: number) {
    since += dt
    for (let i = fires.length - 1; i >= 0; i--) {
      const fire = fires[i]!
      fire.left -= dt
      if (fire.left > 0) continue
      fires.splice(i, 1)
      fire.end?.()
    }
    if (since < EVERY) return
    since = 0
    draw()
  }

  /** Whether what was pushed would go aground there, or into something that stands in the water. */
  function stopped(x: number, y: number, z: number, { room, under, tall }: Shove): boolean {
    const shares = stage.scene.userData as LabSceneShares
    const water = shares.water?.(x, z) ?? shares.sea?.(x, z)
    return (!!water && !(water.depth > 0)) || solidsOf(stage.scene).at(x, z, room, y - under, tall)
  }

  /** Where the page set it anew, the offset is added to that; where it left it, the offset is already in it. */
  function shoving(dt: number) {
    for (const [object, s] of shoves) {
      if (object.position.x === s.wrote.x && object.position.z === s.wrote.z) object.position.sub(s.off)
      if (s.speed.length() > STILL * metre()) {
        const { x, y, z } = object.getWorldPosition(at).add(s.off)
        // What stood in the way of it before is not what it ran into: it may be pushed off again.
        if (stopped(x + s.speed.x * dt, y, z + s.speed.z * dt, s) && !stopped(x, y, z, s)) s.speed.set(0, 0, 0)
        s.off.addScaledVector(s.speed, dt)
        s.speed.multiplyScalar(Math.exp(-DRAG * dt))
      }
      object.position.add(s.off)
      s.wrote.copy(object.position)
    }
  }

  stage.onFrame((dt, time) => {
    if (!(dt > 0)) return
    if (shoves.size) solidsOf(stage.scene).fresh(time)
    shoving(dt)
    if (fires.length) burning(dt)
  })

  /** Blackens an object by giving each of its meshes a darker copy of what it is made of, which others do not share. */
  function char(object: Object3D) {
    object.traverse((o) => {
      const mesh = o as Mesh
      if (!mesh.isMesh) return
      const own = mesh.material
      const dark = [own].flat().map((m) => {
        const copy = m.clone() as Material & { color?: Color }
        copy.color?.multiplyScalar(CHARRED)
        return copy
      })
      mesh.material = Array.isArray(own) ? dark : dark[0]!
      undo.push(() => { mesh.material = own; for (const m of dark) m.dispose() })
    })
  }

  return {
    flames(where, wide, end) {
      fires.push({ at: where, wide, left: BURNS, end })
    },
    burn(object) {
      if (object.userData.burnt) return false
      object.userData.burnt = true
      undo.push(() => { delete object.userData.burnt })
      const size = new Box3().setFromObject(object).getSize(new Vector3())
      const wide = Math.max(metre(), Math.min(size.x, size.z))
      this.flames((out) => object.getWorldPosition(out).setY(out.y + size.y * 0.4), wide, () => char(object))
      return true
    },
    push(object, way) {
      const speed = way.clone().setY(0).setLength(PUSH * metre())
      const shove = shoves.get(object)
      if (shove) shove.speed.add(speed)
      else {
        const box = new Box3().setFromObject(object)
        const size = box.getSize(new Vector3())
        shoves.set(object, { speed, off: new Vector3(), wrote: new Vector3(NaN, 0, NaN), room: Math.min(size.x, size.z) / 2, under: object.getWorldPosition(at).y - box.min.y, tall: size.y })
      }
    },
    reset() {
      for (const [object, s] of shoves) if (object.position.x === s.wrote.x && object.position.z === s.wrote.z) object.position.sub(s.off)
      shoves.clear()
      fires.length = 0
      for (const run of undo.reverse()) run()
      undo = []
      clouds?.fire.clear()
      clouds?.smoke.clear()
    },
  }
}
