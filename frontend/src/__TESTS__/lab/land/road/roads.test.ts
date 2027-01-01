import { describe, expect, it } from 'vitest'
import { type BufferGeometry } from 'three'
import { roadsOf } from '../../../../lab/land/road/roads'

const along = (more: Partial<Parameters<typeof roadsOf>[1]> = {}) => ({ metre: 1, level: null, closed: () => false, own: () => false, ...more })
/** The corners of the road's surface: what is stone belongs to a bridge's walls and piers. */
function corners(g: BufferGeometry) {
  const p = g.attributes.position!
  const c = g.attributes.color!
  return Array.from({ length: p.count }, (_v, i) => ({ x: p.getX(i), y: p.getY(i), z: p.getZ(i), stone: c.getX(i) > 0.2 }))
}

describe('the roads between villages', () => {
  const hills = (x: number) => 20 * Math.sin(x / 40)

  it('lie on the ground over hills, between their corners too', () => {
    const g = roadsOf([[0, 0, 500, 0]], along(), { heightAt: hills })!.geometry
    const all = corners(g)
    const index = g.index!.array
    for (let t = 0; t < index.length; t += 3) {
      const [a, b, c] = [all[index[t]!]!, all[index[t + 1]!]!, all[index[t + 2]!]!]
      const [x, y] = [(a.x + b.x + c.x) / 3, (a.y + b.y + c.y) / 3]
      expect(y - hills(x)).toBeGreaterThan(0)
      expect(y - hills(x)).toBeLessThan(1)
    }
  })

  it('are level across on the side of a hill, on a bank where the ground falls away, and no ground comes through', () => {
    for (const metre of [1, 0.3]) {
      const side = (x: number, z: number) => 0.6 * z + 3 * metre * Math.sin(x / (18 * metre))
      const g = roadsOf([[0, 0, 300 * metre, 0]], along({ metre }), { heightAt: side })!.geometry
      const surface = corners(g).filter((p) => !p.stone)
      for (const p of surface) expect(p.y).toBeGreaterThan(side(p.x, p.z))
      const across = surface.filter((p) => Math.abs(p.x - 150 * metre) < 0.5 * metre).map((p) => p.y)
      expect(Math.max(...across) - Math.min(...across)).toBeLessThan(0.6 * metre)
      const foot = corners(g).filter((p) => p.stone)
      expect(foot.length).toBeGreaterThan(100)
      // The bank goes down into the ground on the lower side.
      expect(foot.some((p) => p.y < side(p.x, p.z))).toBe(true)
    }
  })
  it('meet at one height', () => {
    const side = (x: number, z: number) => 0.3 * z + 0.1 * x
    const g = roadsOf([[0, 0, 200, 0], [100, 0, 100, 150]], along(), { heightAt: side })!.geometry
    const near = corners(g).filter((p) => !p.stone && Math.hypot(p.x - 100, p.z) < 0.6).map((p) => p.y)
    expect(near.length).toBeGreaterThan(3)
    expect(Math.max(...near) - Math.min(...near)).toBeLessThan(0.1)
  })

  it('run at one height where one lies beside another on a slope', () => {
    const side = (_x: number, z: number) => 0.6 * z
    const { steps } = roadsOf([[0, 0, 200, 0], [0, 5, 200, 5]], along(), { heightAt: side })!
    const at = (z: number) => steps.filter((s) => Math.abs(s.az - z) < 0.1 && Math.abs(s.ax - 100) < 1.1)[0]!
    expect(Math.abs(at(0).ay + 5 * at(0).aLeans - at(5).ay)).toBeLessThan(0.1)
  })
  it('stand on no wall, where many lie side by side on a slope, over a gully and under a cliff', () => {
    const land = (x: number, z: number) => 0.8 * z + (Math.abs(x - 60) < 6 ? -40 : 0) + (z > 24 ? 50 : 0)
    const { steps } = roadsOf([0, 5, 10, 15, 20, 25].map((z) => [0, z, 200, z]), along(), { heightAt: land })!
    expect(Math.max(...steps.map((s) => s.ay - land(s.ax, s.az)))).toBeLessThan(16)
  })
  it('climb evenly over rough ground, and not up and down like a saw', () => {
    const rough = (x: number) => 0.2 * x + (Math.sin(x * 0.9) > 0.8 ? 2.5 : 0)
    for (const { ay, by, ax, bx } of roadsOf([[0, 0, 300, 0]], along(), { heightAt: rough })!.steps) expect(Math.abs((by - ay) / (bx - ax))).toBeLessThan(0.45)
  })

  it('are laid to their end however long', () => {
    const g = roadsOf([[0, 0, 30_000, 0]], along(), { heightAt: () => 0 })!.geometry
    expect(Math.max(...corners(g).map((p) => p.x))).toBeCloseTo(30_000, 0)
  })

  it('are laid whole however short, where they join two others, and a bit left over between houses is not', () => {
    expect(roadsOf([[0, 0, 12, 0]], along(), { heightAt: () => 0 })).not.toBeNull()
    expect(roadsOf([[0, 0, 12, 0, 100, 0]], along({ closed: (x: number) => x > 12 }), { heightAt: () => 0 })).toBeNull()
  })

  it('end where the houses begin, so that none runs through one', () => {
    const closed = (x: number) => x > 200
    const g = roadsOf([[0, 0, 500, 0]], along({ closed }), { heightAt: () => 0 })!.geometry
    expect(Math.max(...corners(g).map((p) => p.x))).toBeLessThanOrEqual(200)
  })

  it('go on among the houses to the first street of theirs, and come down to it', () => {
    const g = roadsOf([[0, 0, 500, 0]], along({ closed: (x) => x > 200, meets: (x) => Math.abs(x - 240) < 1.6 }), { heightAt: () => 0 })!.geometry
    const end = Math.max(...corners(g).map((p) => p.x))
    expect(Math.abs(end - 240)).toBeLessThan(2.5)
    for (const p of corners(g)) if (p.x > end - 0.1) expect(p.y).toBeLessThan(0.1)
  })
  it('leave a small gap between the houses of a village to its own streets', () => {
    const closed = (x: number) => (x > 100 && x < 200) || (x > 240 && x < 340)
    const g = roadsOf([[0, 0, 500, 0]], along({ closed, meets: (x) => Math.abs(x - 130) < 1.6 || Math.abs(x - 310) < 1.6 }), { heightAt: () => 0 })!.geometry
    expect(corners(g).some((p) => p.x > 140 && p.x < 300)).toBe(false)
  })

  it('cross a river on a bridge that stands clear of the water, in one piece', () => {
    const bed = (x: number) => (Math.abs(x - 250) < 15 ? -4 : 1)
    const g = roadsOf([[0, 0, 500, 0]], along({ level: 0 }), { heightAt: bed })!.geometry
    const deck = corners(g).filter((p) => !p.stone && Math.abs(p.x - 250) < 15)
    expect(deck.length).toBeGreaterThan(6)
    for (const p of deck) expect(p.y).toBeGreaterThan(1.5)
    // Walls at its sides and piers down into the water.
    expect(corners(g).some((p) => p.stone && p.y < -3)).toBe(true)
  })

  it('cross a gorge from rim to rim, and never go down its walls', () => {
    const gorge = (x: number) => (Math.abs(x - 250) < 20 ? 20 - (20 - Math.abs(x - 250)) * 2 : 20)
    const g = roadsOf([[0, 0, 500, 0]], along({ level: 0 }), { heightAt: gorge })!.geometry
    for (const p of corners(g).filter((c) => !c.stone)) expect(p.y).toBeGreaterThan(19)
  })

  it('carry a road over the river into a village on the other bank', () => {
    const bed = (x: number) => (Math.abs(x - 250) < 15 ? -4 : 6)
    const g = roadsOf([[0, 0, 500, 0]], along({ level: 0, closed: (x) => x > 240 }), { heightAt: bed })!.geometry
    expect(Math.max(...corners(g).map((p) => p.x))).toBeGreaterThanOrEqual(264)
  })

  it('lay no bridge in what is the page\'s own', () => {
    const bed = (x: number) => (Math.abs(x - 250) < 15 ? -4 : 6)
    const g = roadsOf([[0, 0, 500, 0]], along({ level: 0, own: (x) => Math.abs(x - 250) < 60 }), { heightAt: bed })!.geometry
    expect(corners(g).some((p) => Math.abs(p.x - 250) < 59)).toBe(false)
  })

  it('stop at the shore of water too wide to bridge', () => {
    const g = roadsOf([[0, 0, 1000, 0]], along({ level: 0 }), { heightAt: (x) => (x > 300 && x < 700 ? -4 : 1) })!.geometry
    expect(corners(g).some((p) => p.x > 320 && p.x < 680)).toBe(false)
  })

  it('leave no stub of a few metres', () => {
    expect(roadsOf([[0, 0, 100, 0]], along({ closed: (x) => x > 10 }), { heightAt: () => 0 })).toBeNull()
  })
})
