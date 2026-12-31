import { describe, expect, it } from 'vitest'
import { roadsOf } from '../../../../lab/land/road/roads'

const along = (more: Partial<Parameters<typeof roadsOf>[1]> = {}) => ({ metre: 1, level: null, closed: () => false, own: () => false, ...more })
/** The corners of the road's surface: what is stone belongs to a bridge's walls and piers. */
function corners(g: NonNullable<ReturnType<typeof roadsOf>>) {
  const p = g.attributes.position!
  const c = g.attributes.color!
  return Array.from({ length: p.count }, (_v, i) => ({ x: p.getX(i), y: p.getY(i), z: p.getZ(i), stone: c.getX(i) > 0.2 }))
}

describe('the roads between villages', () => {
  const hills = (x: number) => 20 * Math.sin(x / 40)

  it('lie on the ground over hills, between their corners too', () => {
    const g = roadsOf([[0, 0, 500, 0]], along(), { heightAt: hills })!
    const all = corners(g)
    const index = g.index!.array
    for (let t = 0; t < index.length; t += 3) {
      const [a, b, c] = [all[index[t]!]!, all[index[t + 1]!]!, all[index[t + 2]!]!]
      const [x, y] = [(a.x + b.x + c.x) / 3, (a.y + b.y + c.y) / 3]
      expect(y - hills(x)).toBeGreaterThan(0)
      expect(y - hills(x)).toBeLessThan(1)
    }
  })

  it('are laid whole however short, where they join two others, and a bit left over between houses is not', () => {
    expect(roadsOf([[0, 0, 12, 0]], along(), { heightAt: () => 0 })).not.toBeNull()
    expect(roadsOf([[0, 0, 12, 0, 100, 0]], along({ closed: (x: number) => x > 12 }), { heightAt: () => 0 })).toBeNull()
  })

  it('end where the houses begin, so that none runs through one', () => {
    const closed = (x: number) => x > 200
    const g = roadsOf([[0, 0, 500, 0]], along({ closed }), { heightAt: () => 0 })!
    expect(Math.max(...corners(g).map((p) => p.x))).toBeLessThanOrEqual(200)
  })

  it('cross a river on a bridge that stands clear of the water, in one piece', () => {
    const bed = (x: number) => (Math.abs(x - 250) < 15 ? -4 : 1)
    const g = roadsOf([[0, 0, 500, 0]], along({ level: 0 }), { heightAt: bed })!
    const deck = corners(g).filter((p) => !p.stone && Math.abs(p.x - 250) < 15)
    expect(deck.length).toBeGreaterThan(6)
    for (const p of deck) expect(p.y).toBeGreaterThan(1.5)
    // Walls at its sides and piers down into the water.
    expect(corners(g).some((p) => p.stone && p.y < -3)).toBe(true)
  })

  it('cross a gorge from rim to rim, and never go down its walls', () => {
    const gorge = (x: number) => (Math.abs(x - 250) < 20 ? 20 - (20 - Math.abs(x - 250)) * 2 : 20)
    const g = roadsOf([[0, 0, 500, 0]], along({ level: 0 }), { heightAt: gorge })!
    for (const p of corners(g).filter((c) => !c.stone)) expect(p.y).toBeGreaterThan(19)
  })

  it('carry a road over the river into a village on the other bank', () => {
    const bed = (x: number) => (Math.abs(x - 250) < 15 ? -4 : 6)
    const g = roadsOf([[0, 0, 500, 0]], along({ level: 0, closed: (x) => x > 240 }), { heightAt: bed })!
    expect(Math.max(...corners(g).map((p) => p.x))).toBeGreaterThanOrEqual(264)
  })

  it('lay no bridge in what is the page\'s own', () => {
    const bed = (x: number) => (Math.abs(x - 250) < 15 ? -4 : 6)
    const g = roadsOf([[0, 0, 500, 0]], along({ level: 0, own: (x) => Math.abs(x - 250) < 60 }), { heightAt: bed })!
    expect(corners(g).some((p) => Math.abs(p.x - 250) < 59)).toBe(false)
  })

  it('stop at the shore of water too wide to bridge', () => {
    const g = roadsOf([[0, 0, 1000, 0]], along({ level: 0 }), { heightAt: (x) => (x > 300 && x < 700 ? -4 : 1) })!
    expect(corners(g).some((p) => p.x > 320 && p.x < 680)).toBe(false)
  })

  it('leave no stub of a few metres', () => {
    expect(roadsOf([[0, 0, 100, 0]], along({ closed: (x) => x > 10 }), { heightAt: () => 0 })).toBeNull()
  })
})
