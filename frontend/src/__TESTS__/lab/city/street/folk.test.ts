import { Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { folkOf } from '../../../../lab/city/street/folk'
import { herdOf } from '../../../../lab/life/herd'
import { randomOf } from '../../../../lab/city/invent'
import type { CityPlan, CityWaters } from '../../../../types/lab/city'

const plan = { half: 300, parts: [], water: [], green: [], roads: [{ width: 10, line: [-300, 0, -60, 0, 0, 25, 300, 25] }, { width: 12, line: [100, -300, 100, 300] }] } as unknown as CityPlan
/** Boxes on the pavements, across all of it and beside its middle. */
const walls = [{ x: 40, z: 33, halfX: 1, halfZ: 6 }, { x: 60, z: 18.4, halfX: 0.8, halfZ: 0.8 }, { x: -100, z: 6.8, halfX: 0.5, halfZ: 0.5 }]
const off = (w: (typeof walls)[number], x: number, z: number) => Math.hypot(Math.max(0, Math.abs(x - w.x) - w.halfX), Math.max(0, Math.abs(z - w.z) - w.halfZ))

function street() {
  const folk = folkOf(herdOf('person', 60, 1, 1), plan, () => randomOf(11))
  const all = folk.herd.members
  const around: CityWaters = {
    waterAt: () => null, topAt: () => 0,
    stands: (x, z, room) => walls.some((w) => off(w, x, z) < room),
    near: (x, z, far, to) => { for (const m of all) if (!m.gone && Math.hypot(m.x - x, m.z - z) < far + 0.3) to(-1, m.speed, m.x, m.z, 0.3) },
  }
  const [eye, aim] = [new Vector3(0, 20, 60), new Vector3(0, 0, 10)]
  return { all, run: (seconds: number, seen = () => {}) => { for (let t = 0; t < seconds; t += 0.05) { folk.step(0.05, eye, aim, around); seen() } } }
}

describe('the people on the pavements', () => {
  it('go round what stands there and each other, turn back where there is no way, and never jump', () => {
    const { all, run } = street()
    run(0.05)
    expect(all.filter((m) => !m.gone).length).toBeGreaterThan(40)
    const first = all.map((m) => [m.x, m.z] as const)
    let last = all.map((m) => ({ x: m.x, z: m.z, gone: m.gone }))
    let [close, jumps] = [0, 0]
    run(60, () => {
      all.forEach((m, i) => {
        if (m.gone) return
        for (const w of walls) if (off(w, m.x, m.z) < 0.29) throw new Error(`in a wall at ${m.x}, ${m.z}`)
        for (let j = i + 1; j < all.length; j++) if (!all[j]!.gone && Math.hypot(m.x - all[j]!.x, m.z - all[j]!.z) < 0.55) close++
        // Whoever is left far behind walks on in a street that is in sight: that is no jump.
        const step = Math.hypot(m.x - last[i]!.x, m.z - last[i]!.z)
        if (!last[i]!.gone && step > 0.4 && Math.hypot(last[i]!.x, last[i]!.z) < 190) jumps++
      })
      last = all.map((m) => ({ x: m.x, z: m.z, gone: m.gone }))
    })
    expect([close, jumps]).toEqual([0, 0])
    expect(all.filter((m, i) => Math.hypot(m.x - first[i]![0], m.z - first[i]![1]) > 5).length).toBeGreaterThan(35)
  })
})
