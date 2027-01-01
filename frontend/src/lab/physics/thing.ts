import { type Object3D, Quaternion, Vector3 } from 'three'
import type RAPIER from '@dimforge/rapier3d-compat'
import type { LabKeeper as Keeper, LabLoose, LabMaterial, LabPart, LabPoint, LabSoftBody as SoftBody, LabSolid, LabStuff as Stuff, LabThing, LabThingOptions, LabWallPart } from '../../types/lab/physics'
import { vec } from '../vec'
import { boxOf } from './bodies'
import { GROUND, STUFF } from './materials'


const SOFT: readonly LabMaterial[] = ['cloth', 'jelly']
export const materialOf = (given: unknown, fixed: boolean): LabMaterial | 'ground' => (typeof given === 'string' && given in STUFF ? (given as LabMaterial) : fixed ? 'ground' : 'plastic')

/** One thing of a world (ADR-0193). It is there from the moment the page adds it; its body comes when the engine is ready, and again after each Start again. */
export class Thing implements LabThing {
  readonly material: LabMaterial | 'ground'
  readonly stuff: Stuff
  readonly soft: boolean
  rigid: RAPIER.RigidBody | null = null
  gel: SoftBody | null = null
  /** The place now and one step ago: what is drawn lies between them. */
  readonly p = new Vector3()
  readonly q = new Quaternion()
  readonly p0 = new Vector3()
  readonly q0 = new Quaternion()
  readonly lin = new Vector3()
  readonly ang = new Vector3()
  /** The place and the speeds it began with, and whether it was held or pushed. */
  start: { p: Vector3; q: Quaternion; lin: Vector3; ang: Vector3; fixed: boolean; pushes: Vector3 | null } | null = null
  solids: LabSolid[] = []
  half = new Vector3()
  middle = new Vector3()
  radius = 0
  /** The share of its box's face that its shape meets the air with (bodies.ts). */
  slip = 1
  /** In cubic units. */
  volume = 0
  kilos = 0
  fixed: boolean
  carried: boolean
  /** Where the page has put a thing that stays, or one that goes its own way. */
  goal: { at: Vector3; turn: Quaternion } | null = null
  /** Whether the engine looks for what it meets on its way, and not only where it ends up each step. */
  swift = false
  asleep = false
  /** Where it was when the world last asked whether it still goes (world.ts). */
  readonly seen = { p: new Vector3(Infinity), q: new Quaternion() }
  drawn = false
  wet = 0
  /** The surface of the water it lies in, when it was last looked at. */
  waterline = -Infinity
  pushes: Vector3 | null = null
  fresh = true
  /** The change of speed a second that the pulls of the world gave it when it was last awake (forces.ts). */
  readonly pulledBy = new Vector3()
  gone = false
  broken = false
  heat = 0
  burning = false
  /** Seconds it can still burn. */
  fuel = 0
  /** Pieces of pieces are not broken for ever. */
  generation = 0
  /** What it was a piece of, whole. */
  origin: Thing | null = null
  /** What it stands with, for what was left standing of something larger, and its own place in that. */
  wall: { all: Set<LabWallPart>; part: LabWallPart } | null = null
  pushedAside: { x: number; z: number; radius: number; volume: number } | null = null

  readonly part: LabPart
  readonly options: LabThingOptions
  readonly keeper: Keeper
  readonly id: number
  /** Came in after the opening: it is not there when all starts again. */
  readonly later: boolean
  readonly loose: LabLoose | null

  constructor(part: LabPart, options: LabThingOptions, keeper: Keeper, id: number, later: boolean, loose: LabLoose | null = null) {
    this.part = part
    this.options = options
    this.keeper = keeper
    this.id = id
    this.later = later
    this.loose = loose
    this.fixed = options.fixed === true
    this.carried = loose?.carried === true
    this.material = materialOf(options.material, this.fixed)
    this.stuff = this.material === 'ground' ? GROUND : STUFF[this.material]
    this.soft = !this.fixed && !loose && (options.soft ?? SOFT.includes(this.material as LabMaterial))
    vec(options.speed, this.lin)
    vec(options.spin, this.ang)
    this.fuel = this.stuff.burns
  }

  measure() {
    if (!this.solids.length) this.solids = this.part.solids()
    Object.assign(this, boxOf(this.solids))
    this.radius = this.half.length()
  }

  get mesh(): Object3D | null { return this.part.mesh }
  get weight() { return this.kilos }
  get breaks(): number { return this.options.breaks === false ? Infinity : typeof this.options.breaks === 'number' ? this.options.breaks : this.stuff.breaks }
  get moves() { return !this.gone && !this.broken && !this.fixed && !this.carried }
  get resting() { return this.fixed || this.asleep }
  get position() {
    // One that has broken is where it broke, and not where it was last drawn, which lies between two steps.
    if (!this.rigid && !this.gel && !this.broken) this.part.read(this.p, this.q)
    return this.p.clone()
  }
  get speed() { return this.lin.clone() }
  set speed(to: Vector3) {
    vec(to, this.lin)
    this.rigid?.setLinvel(this.lin, true)
    const body = this.gel?.body
    if (body) for (let i = 0; i < body.numParticles(); i++) body.setParticleVelocity(i, this.lin)
  }
  get spin() { return this.ang.clone() }
  set spin(to: Vector3) {
    vec(to, this.ang)
    this.rigid?.setAngvel(this.ang, true)
  }
  kick(speed: LabPoint, at?: LabPoint) {
    if (this.fixed || this.gone) return
    const by = vec(speed)
    if (this.gel) this.gel.shift(by)
    else if (this.rigid && at) {
      this.rigid.applyImpulseAtPoint(by.multiplyScalar(this.kilos), vec(at), true)
      this.felt()
    } else this.speed = this.lin.clone().add(by)
  }
  force(newtons: LabPoint | null) {
    this.pushes = newtons ? vec(newtons) : null
    this.rigid?.wakeUp()
    this.gel?.body.wakeUp()
  }
  move(to: LabPoint) {
    const at = vec(to)
    const by = at.clone().sub(this.position)
    this.lin.set(0, 0, 0)
    this.ang.set(0, 0, 0)
    if (this.gel) {
      const { body } = this.gel
      for (let i = 0; i < body.numParticles(); i++) {
        const v = body.particlePosition(i)
        body.setParticlePosition(i, { x: v.x + by.x, y: v.y + by.y, z: v.z + by.z })
        body.setParticleVelocity(i, this.lin)
      }
    }
    this.p.copy(at)
    this.p0.copy(at)
    this.place()
    if (!this.gel) this.part.write(this.p, this.q)
  }
  /** Tells the engine where it is and how it goes. */
  place() {
    if (!this.rigid) return
    this.rigid.setTranslation(this.p, true)
    this.rigid.setRotation(this.q, true)
    if (this.fixed) return
    this.rigid.setLinvel(this.lin, true)
    this.rigid.setAngvel(this.ang, true)
    this.drawn = this.asleep = false
  }
  /** Reads back how fast the engine says it goes. */
  felt() {
    if (!this.rigid) return
    this.rigid.linvel(this.lin)
    this.rigid.angvel(this.ang)
  }
  hold(on = true) {
    if (this.soft || this.fixed === on) return
    this.fixed = on
    this.lin.set(0, 0, 0)
    this.ang.set(0, 0, 0)
    // 0 moves, 1 stands: RigidBodyType, which only the engine itself could be asked for.
    this.rigid?.setBodyType(on ? 1 : 0, true)
    // What was made to stay has a form for the engine that nothing loose can have.
    if (!on && this.options.fixed) this.keeper.remake(this)
    this.drawn = this.asleep = false
  }
  burn() { this.keeper.light(this) }
  putOut() { this.burning = false; this.heat = 0 }
  break() { this.keeper.breakUp(this, 0) }
  remove() { this.keeper.drop(this) }
}
