import { Color, Vector3 } from 'three'
import type { LabPuff, LabSceneShares, LabStage } from '../../types/lab'
import type { LabBurst, LabBurstOptions } from '../../types/lab/burst'
import type { LabAround as Around } from '../../types/lab/physics'
import type { Thing } from './thing'

// Fire (ADR-0193): what burns heats what is near it, until that burns too; water, rain and a place without air put it out. It draws itself.

/** Fire is looked at so often, in seconds. */
const EVERY = 0.1
/** How far off it heats, in metres past the thing itself, and how much more over it and down the wind. */
const NEAR = 1.5
const RISES = 1.6
const LEANS = 0.12
/** The air it needs, in kilograms a cubic metre, and the share of water that puts it out. */
const BREATHES = 0.2
const SOAKED = 0.25
const DRIES = 0.12
/** A thing burns as long as its material says for each metre of it, and no shorter than this share. */
const SMALL = 0.25
const MOST_PUFFS = 24
const SMOKES = 0.2
/** How often, at each look, what burns near the ground lights it, and how large it has to be for that, in metres from its middle: a campfire or a torch stays itself. */
const [CATCHES, BIG] = [0.02, 1.5]

interface Cloud { emit(puff: LabPuff): void; clear(): void }
type Particles = (stage: LabStage, options: { kind: string; max: number }) => Cloud
type Burst = (stage: LabStage, options: LabBurstOptions) => LabBurst
/** How high the pieces of a blast fly, as a share of how far it reaches. */
const THROWN = 0.8

export function firesOf(stage: LabStage, over: (thing: Thing) => void, lights: (x: number, z: number) => void) {
  let clouds: { fire: Cloud; smoke: Cloud; boom: LabBurst | null } | null = null
  let since = 0
  /** What burns, as it was at the last look: asked for by everything that lives, at every step. */
  let alight: Thing[] = []
  const [gap, at, up] = [new Vector3(), new Vector3(), new Vector3()]
  const draw = () => {
    const { particles, burst } = (globalThis as { fx?: { particles?: Particles; burst?: Burst } }).fx ?? {}
    return (clouds ??= particles ? { fire: particles(stage, { kind: 'fire', max: 1500 }), smoke: particles(stage, { kind: 'smoke', max: 900 }), boom: burst?.(stage, { kind: 'fire' }) ?? null } : null)
  }
  const breathes = (around: Around) => !around.submerged && around.air > BREATHES
  function light(thing: Thing, around: Around) {
    if (thing.burning || thing.fuel <= 0 || !thing.stuff.burns || !breathes(around) || thing.wet > SOAKED) return
    thing.burning = true
    thing.heat = thing.stuff.catches
  }
  function warm(from: Thing, things: readonly Thing[], around: Around) {
    for (const to of things) {
      if (to === from || to.burning || !to.stuff.burns || to.fuel <= 0 || to.gone || to.broken || to.wet > SOAKED) continue
      gap.copy(to.p).sub(from.p)
      const reach = NEAR * around.metre + (from.radius + to.radius) * 0.8
      const far = gap.length()
      if (far > reach * RISES) continue
      // Hot air rises and goes with the wind.
      const above = Math.max(0, gap.y / (far || 1)) * (RISES - 1)
      const blown = LEANS * (gap.dot(around.wind) / (far || 1))
      const near = 1 - far / (reach * Math.max(0.3, 1 + above + Math.max(-0.7, Math.min(1.5, blown))))
      if (near <= 0) continue
      to.heat += EVERY * near * 1.5
      if (to.heat >= to.stuff.catches) light(to, around)
    }
  }
  function show(thing: Thing, metre: number, puffs: number) {
    const cloud = draw()
    if (!cloud) return
    const wide = Math.max(thing.radius * 0.7, 0.05 * metre)
    at.copy(thing.p).add(up.copy(thing.middle).applyQuaternion(thing.q))
    if (thing.gel) at.copy(thing.position)
    at.y += thing.half.y * 0.3
    // The puffs of the library rise in units; here they rise by the size of what burns.
    cloud.fire.emit({ position: at, count: puffs, spread: wide * 0.6, size: wide * 0.55, velocity: [0, wide * 1.8, 0], scatter: wide * 0.5, life: 0.55, opacity: 0.35, heat: 0.8 })
    if (Math.random() < SMOKES) cloud.smoke.emit({ position: up.copy(at).setY(at.y + wide), count: 1, spread: wide * 0.4, size: wide * 0.5, velocity: [0, wide * 1.2, 0], life: 2.4, color: '#5a5552', opacity: 0.22 })
  }
  return {
    light,
    /** Makes its flames and smoke ready ahead of time, as the first of them would hold up the picture. */
    prepare: () => { draw() },
    /** Called at every step with all that is in the world. */
    step(things: readonly Thing[], around: Around, rain: number, dt: number) {
      since += dt
      if (since < EVERY - 1e-9) return
      since = 0
      const burning = alight = things.filter((t) => t.burning && !t.gone && !t.broken)
      if (!burning.length) return
      const puffs = Math.max(1, Math.min(4, Math.round(MOST_PUFFS / burning.length)))
      for (const thing of burning) {
        if (thing.wet > SOAKED || !breathes(around) || thing.heat <= 0) { thing.putOut(); continue }
        if (rain) thing.heat -= rain * DRIES * EVERY * 10
        thing.fuel -= EVERY / Math.max(SMALL, (2 * thing.radius) / around.metre)
        warm(thing, things, around)
        thing.part.char(Math.min(1, 1 - thing.fuel / thing.stuff.burns))
        show(thing, around.metre, puffs)
        // What burns on the ground sets the grass and the woods beside it alight.
        const { land } = stage.scene.userData as LabSceneShares
        if (thing.radius >= BIG * around.metre && Math.random() < CATCHES && thing.p.y - thing.half.y - (land?.heightAt(thing.p.x, thing.p.z) ?? 0) < 2 * around.metre) lights(thing.p.x, thing.p.z)
        if (thing.fuel <= 0) { thing.burning = false; over(thing) }
      }
    },
    burning: () => alight.some((t) => t.burning),
    near(x: number, z: number, within: number) {
      return alight.find((t) => t.burning && Math.hypot(t.p.x - x, t.p.z - z) < within + t.radius)?.p ?? null
    },
    /** A ball of fire and its smoke, for a blast. */
    ball(place: Vector3, reach: number, fire: boolean) {
      const cloud = draw()
      if (!cloud) return
      const wide = reach * 0.22
      if (fire && cloud.boom) {
        cloud.boom.height = reach * THROWN
        cloud.boom.go(1, place)
        return
      }
      if (fire) cloud.fire.emit({ position: place, count: 60, spread: wide * 0.5, scatter: wide * 2.2, size: wide * 0.6, life: 0.6, heat: 1.6 })
      cloud.smoke.emit({ position: place, count: 26, spread: wide * 0.7, scatter: wide * 0.9, size: wide * 0.5, velocity: new Vector3(0, wide * 1.1, 0), life: 1.9, color: new Color('#8a837b'), opacity: 0.4 })
    },
    clear() { alight = []; since = 0; clouds?.fire.clear(); clouds?.smoke.clear(); clouds?.boom?.reset() },
  }
}
