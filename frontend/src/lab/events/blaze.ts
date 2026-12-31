import { airless } from '../field/air'
import { Vector3 } from 'three'
import type { LabBlazing, LabPuff, LabSceneShares, LabStage } from '../../types/lab'
import { isSmall } from '../small'

// Fire in the houses a page built itself (ADR-0215): lit where a cause writes heat, or by what burns beside it, it burns for a while and comes down.

/** So long it burns before it falls, and so long beside a fire before it catches, in seconds. */
const [BURNS, CATCHES] = [25, 3]
/** So far from its walls a fire still sets it alight, in metres. */
const REACH = 4
/** It looks so often, in seconds. */
const EVERY = 0.5
/** Rain harder than this, or water deeper than this in metres, puts it out. */
const [RAIN, DEEP] = [0.25, 0.3]

/** The fire of one house: so many tongues of flame a second and so much smoke, from a first flame to all of it alight in so many seconds. */
const [FLAMES, SMOKES, TAKES_HOLD] = [45, 5, 8]
const FLAME_S = 1.1
/** At most so many puffs, and on a phone; where much burns each house has fewer. */
const MOST = { fire: [1200, 400], smoke: [600, 200] } as const
/** How large a tongue of flame is, by the height of its house, and how much of them comes out of the walls and not the roof. */
const [TONGUE, FROM_WALLS] = [0.17, 0.4]

type Spot = { x: number; z: number }
interface Cloud { emit(puff: LabPuff): void; clear(): void }
type Particles = (stage: LabStage, options: { kind: string; max: number }) => Cloud

export function blazeOf(stage: LabStage, houses: {
  all: () => LabBlazing[]
  /** What burns that is not one of these houses. */
  others: (x: number, z: number, within: number) => Spot | null
  fall: (house: LabBlazing) => void
  /** Whether anything but these houses burns. */
  burning: () => boolean
}) {
  const shares = stage.scene.userData as LabSceneShares
  const metre = () => shares.metre ?? shares.land?.metre ?? 1
  /** Seconds each has burnt, and seconds each has stood beside a fire. */
  const alight = new Map<LabBlazing, number>()
  const warmed = new Map<LabBlazing, number>()
  let clouds: { fire: Cloud; smoke: Cloud } | null = null
  let since = 0
  const most = (of: keyof typeof MOST) => MOST[of][isSmall() ? 1 : 0]
  const at = new Vector3()
  const wet = (h: LabBlazing) => (shares.rain ?? 0) > RAIN || (shares.water?.(h.centre.x, h.centre.z)?.depth ?? 0) > DEEP * metre()
  const far = (h: LabBlazing, x: number, z: number) => Math.hypot(h.centre.x - x, h.centre.z - z) - Math.max(h.size.x, h.size.z) / 2

  function light(h: LabBlazing) {
    if (!airless(shares) && h.root.visible && !alight.has(h) && !wet(h)) alight.set(h, 0)
  }
  function near(x: number, z: number, within: number): Spot | null {
    for (const h of alight.keys()) if (far(h, x, z) < within) return { x: h.centre.x, z: h.centre.z }
    return null
  }
  function draw(h: LabBlazing, burnt: number, dt: number) {
    const { particles } = (globalThis as { fx?: { particles?: Particles } }).fx ?? {}
    if (!particles) return
    clouds ??= { fire: particles(stage, { kind: 'fire', max: most('fire') }), smoke: particles(stage, { kind: 'smoke', max: most('smoke') }) }
    const high = h.size.y
    const hold = 0.15 + 0.85 * Math.min(1, burnt / TAKES_HOLD)
    // As many as fit, spread evenly over time: a handful twice a second flared up and went out in step.
    const often = (a: number) => Math.floor(a * dt + Math.random())
    const flames = Math.min(FLAMES * hold, (most('fire') * 0.8) / FLAME_S / alight.size)
    for (let n = often(flames); n > 0; n--) {
      const [x, z] = [(Math.random() - 0.5) * h.size.x, (Math.random() - 0.5) * h.size.z]
      const wall = Math.random() < FROM_WALLS
      // Out of a wall as through its windows, or up through the roof.
      const onX = Math.random() < h.size.z / (h.size.x + h.size.z)
      at.set(wall && onX ? Math.sign(x) * h.size.x * 0.5 : x * 0.9, wall ? high * (Math.random() * 0.5 - 0.2) : high * (0.2 + 0.25 * Math.random()), wall && !onX ? Math.sign(z) * h.size.z * 0.5 : z * 0.9).add(h.centre)
      clouds.fire.emit({ position: at, size: high * TONGUE * (0.6 + 0.8 * Math.random()), grow: -0.4, velocity: [0, high * 0.35, 0], scatter: high * 0.08, life: FLAME_S, color: Math.random() < 0.6 ? '#ff5a10' : '#ff9a20', opacity: 0.5, heat: 0.7 })
    }
    for (let n = often(Math.min(SMOKES * hold, (most('smoke') * 0.8) / 8 / alight.size)); n > 0; n--) {
      at.set((Math.random() - 0.5) * h.size.x * 0.7, high * 0.55, (Math.random() - 0.5) * h.size.z * 0.7).add(h.centre)
      clouds.smoke.emit({ position: at, size: high * 0.3, grow: 4, velocity: [0, high * 0.6, 0], life: 8, color: '#7d766f', opacity: 0.45 })
    }
  }
  /** What stands beside a fire catches. The houses are looked for only while something burns: before, the page may not have built them all. */
  function catches(dt: number) {
    if (!alight.size && !houses.burning()) return warmed.clear()
    for (const h of houses.all()) {
      if (!h.root.visible || alight.has(h)) continue
      const within = Math.max(h.size.x, h.size.z) / 2 + REACH * metre()
      const beside = houses.others(h.centre.x, h.centre.z, within) ?? near(h.centre.x, h.centre.z, within)
      const heat = beside ? (warmed.get(h) ?? 0) + dt : 0
      warmed.set(h, heat)
      if (heat >= CATCHES) light(h)
    }
  }
  function look(dt: number) {
    catches(dt)
    for (const [h, burnt] of alight) {
      if (!h.root.visible || wet(h)) alight.delete(h)
      else if (burnt + dt < BURNS) alight.set(h, burnt + dt)
      else { alight.delete(h); houses.fall(h) }
    }
  }
  return {
    near,
    burning: () => alight.size > 0,
    ignite(x: number, z: number) {
      for (const h of houses.all()) if (far(h, x, z) <= metre()) light(h)
    },
    step(dt: number) {
      since += dt
      for (const [h, burnt] of alight) if (h.root.visible) draw(h, burnt, dt)
      if (since < EVERY) return
      look(since)
      since = 0
    },
    reset() {
      alight.clear()
      warmed.clear()
      since = 0
      clouds?.fire.clear()
      clouds?.smoke.clear()
    },
  }
}
