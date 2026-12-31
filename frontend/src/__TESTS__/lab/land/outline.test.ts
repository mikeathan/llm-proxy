import { describe, expect, it } from 'vitest'
import { invent } from '../../../lab/city/invent'
import { outlineOf } from '../../../lab/land/outline'
import { settleOf } from '../../../lab/land/settle'
import type { LabLandPlan } from '../../../types/lab/land'

const ways = Array.from({ length: 24 }, (_v, k) => (k / 24) * Math.PI * 2)
const spread = (reaches: number[]) => Math.max(...reaches) / Math.min(...reaches)

describe('the edge of a town', () => {
  it('reaches much farther some ways than others, and another town another way', () => {
    for (const seed of [1, 11, 57]) {
      const { reach } = outlineOf(seed)
      const all = ways.map((a) => reach(Math.cos(a), Math.sin(a)))
      expect(spread(all)).toBeGreaterThan(1.5)
      expect(Math.min(...all)).toBeGreaterThanOrEqual(0.5)
      expect(Math.max(...all)).toBeLessThanOrEqual(1.45)
    }
    expect(outlineOf(1).reach(1, 0)).not.toBeCloseTo(outlineOf(2).reach(1, 0), 2)
  })
  it('never pulls in on a real place, whose own buildings the invented ones would stand on', () => {
    for (const seed of [1, 11, 57]) {
      const all = ways.map((a) => outlineOf(seed, false, 1).reach(Math.cos(a), Math.sin(a)))
      expect(Math.min(...all)).toBeGreaterThanOrEqual(1)
      expect(Math.max(...all)).toBeGreaterThan(1.2)
    }
  })
  it('keeps the blocks of a made-up city within what its streets reach', () => {
    for (const seed of [3, 11, 41]) {
      const { reach } = outlineOf(seed)
      const plan = invent({ style: 'modern', seed, park: 0.05, river: false })
      const beyond = plan.parts.filter((p) => {
        const [x, z] = [p.rings[0]![0]!, p.rings[0]![1]!]
        return Math.hypot(x, z) / plan.half / reach(x, z) > 1.75 + 0.25
      })
      expect(beyond.length).toBe(0)
    }
  })
  it('is no circle for a made-up city', () => {
    for (const seed of [3, 11]) {
      const plan = invent({ style: 'modern', seed, park: 0.05, river: false })
      const far = ways.map(() => 0)
      for (const part of plan.parts) {
        const [x, z] = [part.rings[0]![0]!, part.rings[0]![1]!]
        const k = Math.round(((Math.atan2(z, x) / (Math.PI * 2) + 1) % 1) * 24) % 24
        far[k] = Math.max(far[k]!, Math.hypot(x, z))
      }
      expect(spread(far)).toBeGreaterThan(1.4)
    }
  })
  it('is no circle for a village', () => {
    const settled = settleOf({ size: 40, metre: 0.1, seed: 4, villages: 1, level: null, height: () => 0 } as unknown as LabLandPlan)
    const reaches = settled.villages.map((v) => spread(ways.map((a) => {
      let r = 0
      while (r < v.r * 3 && settled.builtAt(v.x + Math.cos(a) * r, v.z + Math.sin(a) * r) > 0.1) r += v.r / 20
      return Math.max(r, v.r / 20)
    })))
    expect(reaches.length).toBeGreaterThan(2)
    expect(reaches.reduce((a, b) => a + b, 0) / reaches.length).toBeGreaterThan(1.7)
  })
})
