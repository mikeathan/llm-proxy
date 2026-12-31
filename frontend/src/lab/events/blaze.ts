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
  function draw(h: LabBlazing) {
    const { particles } = (globalThis as { fx?: { particles?: Particles } }).fx ?? {}
    if (!particles) return
    clouds ??= { fire: particles(stage, { kind: 'fire', max: isSmall() ? 400 : 1200 }), smoke: particles(stage, { kind: 'smoke', max: isSmall() ? 200 : 600 }) }
    const wide = Math.max(h.size.x, h.size.z) / 2
    at.set(h.centre.x, h.centre.y, h.centre.z)
    clouds.fire.emit({ position: at, count: 8, spread: wide, size: h.size.y * 0.5, grow: -0.3, velocity: [0, h.size.y, 0], scatter: h.size.y * 0.2, life: 1.2, color: Math.random() < 0.6 ? '#ff5a10' : '#ff9a20', opacity: 0.9, heat: 1.4 })
    clouds.smoke.emit({ position: at.setY(at.y + h.size.y), count: 1, spread: wide * 0.6, size: h.size.y * 0.6, grow: 3, velocity: [0, h.size.y, 0], life: 8, color: '#4a4440', opacity: 0.45 })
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
      else if (burnt + dt < BURNS) { alight.set(h, burnt + dt); draw(h) }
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
