import { Box3, BufferAttribute, BufferGeometry, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { houseOf } from '../../../lab/land/houses'
import { bedOf } from '../../../lab/land/road/bed'
import { FALL, FOUNDATION, sitesOf } from '../../../lab/land/sites'

const shape = new Box3(new Vector3(-5, 0, -4), new Vector3(5, 6, 4))
const ask = (x: number, z: number, turn = 0) => ({ x, z, turn, wide: 1, scale: 1 })
const on = (heightAt: (x: number, z: number) => number, onWay: (x: number, z: number) => boolean = () => false) => sitesOf({ metre: 1, heightAt, onWay })

describe('the place of a house', () => {
  it('has its floor over the highest ground under it, and a foundation down to the lowest', () => {
    const slope = (x: number) => x * 0.25
    const { y } = on(slope).take(ask(20, 0), shape)!
    expect(y).toBeGreaterThan(slope(25))
    expect(y - FOUNDATION).toBeLessThan(slope(15))
    expect(FOUNDATION).toBeGreaterThan(FALL)
    for (const kind of ['cottage', 'house', 'flats', 'church', 'adobe'] as const) for (const g of Object.values(houseOf(kind))) {
      g.computeBoundingBox()
      expect(g.boundingBox!.min.y).toBeCloseTo(-FOUNDATION)
    }
  })
  it('is no place where the ground falls too far, where a road runs under a corner, or in another house', () => {
    expect(on((x) => x * 0.5).take(ask(0, 0), shape)).toBeNull()
    expect(on(() => 0, (x, z) => x > 4 && z > 3).take(ask(0, 0), shape)).toBeNull()
    const sites = on(() => 0)
    expect(sites.take(ask(0, 0), shape)).not.toBeNull()
    expect(sites.take(ask(8, 3, 0.7), shape)).toBeNull()
    expect(sites.take(ask(12, 0), shape)).not.toBeNull()
  })
  it('turns a house along a slope with its door to the hill, and leaves it as it was on level ground', () => {
    const turn = on((x) => x * 0.3).turned(0, 0, 1)
    expect([Math.sin(turn), Math.cos(turn)]).toEqual([expect.closeTo(1), expect.closeTo(0)])
    expect(on(() => 2).turned(0, 0, 1)).toBe(1)
  })
  it('tells what grows how near the walls are', () => {
    const sites = on(() => 0)
    sites.take(ask(0, 0), shape)
    expect(sites.covers(6, 0, 2)).toBe(true)
    expect(sites.covers(9, 0, 2)).toBe(false)
  })
})

describe('a road where a crater is dug', () => {
  it('is torn away in the hole, goes over its rim, and lies as before when the land is made whole', () => {
    const hole = { deep: 0 }
    const heightAt = (x: number) => (Math.abs(x) < 10 ? -hole.deep : Math.abs(x) < 15 ? hole.deep * 0.2 : 0)
    const road = new BufferGeometry().setAttribute('position', new BufferAttribute(new Float32Array([-30, 0.4, 0, -12, 0.4, 0, 0, 0.4, 0]), 3))
    const bed = bedOf(heightAt, () => 1)
    bed.lay({ geometry: road, decks: new Uint32Array(0), steps: [[-30, -12], [-12, 0]].map(([ax, bx]) => ({ ax: ax!, az: 0, ay: 0.4, aLeans: 0, bx: bx!, bz: 0, by: 0.4, bLeans: 0, half: 3, bank: 0 })) })
    expect(bed.heightAt(-12, 0)).toBeCloseTo(0.4)
    bed.dug(0, 0, 10, () => { hole.deep = 4 })
    const y = [0, 1, 2].map((i) => road.attributes.position!.getY(i))
    expect(y[0]).toBeCloseTo(0.4)
    expect(y[1]).toBeCloseTo(1.2)
    expect(y[2]).toBeLessThan(-4)
    // So it is for what stands there.
    expect(bed.heightAt(-5, 0)).toBe(-4)
    expect(bed.heightAt(-20, 9)).toBe(0)
    bed.reset()
    expect(road.attributes.position!.getY(2)).toBeCloseTo(0.4)
  })
})
