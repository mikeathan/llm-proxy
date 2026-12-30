import { Vector4 } from 'three'
import { particles } from '../looks/particles'
import { isSmall } from '../small'
import type { LabSceneShares, LabSplash, LabStage } from '../../types/lab'

// What water does where a thing comes into it (ADR-0208): a crown thrown out round it, a jet that rises after it where it went in, foam and rings that spread.
// fx.world asks for it (physics/world.ts), so that no page draws a splash of its own, which came out as a few dots. All of it is by the speed and the width of
// what came in, in the scene's units.

export const MOST_RINGS = 6
/** Metres a second; faster than this throws up no more water, and no thing wider than this share. */
const FASTEST = 25
/** The crown leaves at these shares of the speed it came in with: out, and up. */
const OUT = 0.22
const UP = 0.5
/** The jet comes this long after, for a thing a metre across, and longer for a wider one; it goes up at this share. */
const JET_AFTER = 0.3
const JET_UP = 0.55
const DROPS = 2500
/** A phone has so much of the drops. */
const PHONE = 0.5
/** No more splashes than this are thrown up within so many seconds: a flood that drops a yard of crates into water asks for dozens at once. */
const AT_ONCE = 4
const WITHIN = 0.25
const WATER = '#eef7fb'

const clamp = (v: number, low: number, high: number) => Math.max(low, Math.min(high, v))

/** The rings for the water's shader (x, z, when, radius), and the call that makes a splash. `now` is the water's own time. */
export function splashesOn(stage: LabStage) {
  // A Vector4 begins with w = 1, which here is a ring a unit wide.
  const rings = Array.from({ length: MOST_RINGS }, () => new Vector4(0, 0, 0, 0))
  const shares = stage.scene.userData as LabSceneShares
  /** The single drops, which are sharp, and the white water, which is soft. */
  let drops: ReturnType<typeof particles> | null = null
  let spray: ReturnType<typeof particles> | null = null
  let jets: { after: number; run: () => void }[] = []
  let now = 0
  let next = 0
  const share = isSmall() ? PHONE : 1
  /** When the last splashes were. */
  let lately: number[] = []
  const clear = () => {
    jets = []
    lately = []
    for (const ring of rings) ring.set(0, 0, 0, 0)
    drops?.clear()
    spray?.clear()
  }
  stage.onFrame((dt, time) => {
    // Started again: nothing that was in the air is there.
    if (time < now) clear()
    now = time
    if (!jets.length) return
    for (const jet of jets) if ((jet.after -= dt) <= 0) jet.run()
    jets = jets.filter((jet) => jet.after > 0)
  })
  const splash: LabSplash = ({ x, y, z, speed, radius }) => {
    const metre = shares.metre ?? 1
    if (!Number.isFinite(x + y + z + speed + radius) || !(speed > 0) || !(radius > 0)) return
    lately = lately.filter((when) => now - when < WITHIN)
    if (lately.length >= AT_ONCE) return
    lately.push(now)
    const v = Math.min(speed, FASTEST * metre)
    const gravity = shares.gravity ?? 9.8 * metre
    const falls = () => shares.gravity ?? 9.8 * (shares.metre ?? 1)
    drops ??= particles(stage, { kind: 'sparks', max: DROPS * share, drag: 0.12, turbulence: 0, gravity: falls })
    spray ??= particles(stage, { kind: 'spray', max: (DROPS / 2) * share, drag: 0.3, turbulence: 0.1, gravity: falls })
    // How much water moves: by the width, and by how fast against how fast a fall of that width is.
    const power = clamp(v / Math.sqrt(gravity * radius * 2), 0.3, 3)
    const life = 2 * Math.sqrt((2 * UP * v) / gravity) + 0.3
    const drop = { life, size: radius * 0.05, grow: 0, color: WATER, opacity: 0.8, heat: 0 }
    const mist = { life: life * 0.7, size: radius * 0.09, grow: 1.2, color: WATER, opacity: 0.45 }
    const count = Math.round((120 + 220 * power) * share)
    for (let i = 0; i < count; i++) {
      const way = (i / count) * Math.PI * 2 + Math.random() * 0.3
      const [cos, sin] = [Math.cos(way), Math.sin(way)]
      const [out, up] = [OUT * v * (0.4 + Math.random() * 0.8), UP * v * (0.3 + Math.random() * 0.8)]
      const from = { position: [x + cos * radius, y + radius * 0.1, z + sin * radius] as [number, number, number], velocity: [cos * out, up, sin * out] as [number, number, number], spread: radius * 0.2, scatter: v * 0.05 }
      drops.emit({ ...drop, ...from })
      if (i % 4 === 0) spray.emit({ ...mist, ...from, velocity: [cos * out * 0.7, up * 0.7, sin * out * 0.7] })
    }
    // White water thrown low and wide.
    spray.emit({ ...mist, position: [x, y, z], velocity: [0, v * 0.1, 0], count: Math.round(20 * power), spread: radius * 1.3, scatter: v * 0.1, size: radius * 0.25, life: 0.8 })
    jets.push({
      after: JET_AFTER * Math.sqrt((radius * 2) / metre),
      run: () => {
        for (let i = 0; i < 40; i++) {
          const share = i / 40
          const from = { position: [x, y, z] as [number, number, number], velocity: [0, JET_UP * v * (0.3 + 0.7 * share), 0] as [number, number, number], spread: radius * 0.25 * (1 - share), scatter: v * 0.025 }
          drops!.emit({ ...drop, ...from, count: 4, size: radius * (0.12 - 0.07 * share) })
          if (i % 3 === 0) spray!.emit({ ...mist, ...from, size: radius * (0.16 - 0.1 * share) })
        }
      },
    })
    rings[next]!.set(x, z, now, radius)
    next = (next + 1) % MOST_RINGS
  }
  return { rings, splash, clear }
}
