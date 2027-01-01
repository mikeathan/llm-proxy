import { describe, expect, it } from 'vitest'
import { carriedBy, seaRound } from '../../../lab/water/surf'
import { filmOf, shallowWater } from '../../../lab/water/water'
import type { LabLandShare } from '../../../types/lab/land'

// A flood beyond the square it is worked out in (ADR-0223): it went on to the horizon in straight folds, and began there as a white line.

const SIZE = 160
const CELLS = 64
const CELL = SIZE / (CELLS - 1)

/** Water over a flat land, or over a sea of that depth, whose height along the right edge goes up and down by a metre. */
function heaped(ground: number) {
  const flow = shallowWater(SIZE, CELLS, 0, () => ground)
  flow.film = filmOf(SIZE, 1)
  const tops = new Float32Array(CELLS * CELLS)
  for (let i = 0; i < tops.length; i++) {
    flow.depth[i] = Math.max(0, -ground) + 3 + Math.cos((Math.floor(i / CELLS) * Math.PI) / 4)
    tops[i] = ground + flow.depth[i]!
  }
  const carried = carriedBy(flow, CELLS, tops, () => true)
  for (let k = 0; k < 20; k++) carried.update(1 / 10)
  const land = { size: 1000, level: 0, metre: 1, dug: 0, heightAt: () => ground } as unknown as LabLandShare
  const sea = seaRound(SIZE, CELLS, 0, 4, flow, () => land)
  sea.update(tops, carried)
  const { position, stain } = sea.geometry.attributes
  /** The places in a line that lies so many cells beyond the right edge, away from its ends. */
  const line = (from: number, to: number) => Array.from({ length: position!.count }, (_v, v) => v)
    .filter((v) => { const out = (position!.getX(v) - SIZE / 2) / CELL; return out >= from && out < to && Math.abs(position!.getZ(v)) < SIZE / 4 })
  const swings = (from: number, to: number) => { const ys = line(from, to).map((v) => position!.getY(v)); return Math.max(...ys) - Math.min(...ys) }
  return { carried, stain: stain!, line, swings }
}

describe('a flood beyond the edge of its square', () => {
  it('levels out, and does not go on in folds', () => {
    const { swings } = heaped(0.5)
    expect(swings(-0.01, 0.01)).toBeGreaterThan(1.9)
    expect(swings(14, 17)).toBeLessThan(0.5)
  })

  it('leaves the waves of a sea as they run', () => {
    expect(heaped(-4).swings(14, 17)).toBeGreaterThan(1)
  })

  it('is drawn as a flood from the edge on', () => {
    const { carried, stain, line } = heaped(0.5)
    expect(carried.stain[CELLS * 32 + CELLS - 1]).toBe(1)
    for (const v of line(-0.01, 3)) expect(stain.getX(v)).toBeGreaterThan(0.95)
  })
})
