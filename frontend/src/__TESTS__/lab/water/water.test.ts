import { describe, expect, it, vi } from 'vitest'
import { carriedBy, feltIn, offCliffs, onLand, runAshore, seaRound } from '../../../lab/water/surf'
import { shallowWater } from '../../../lab/water/water'

// Whole minutes of water are worked out here. With coverage on a slow computer one test takes 4 of the usual 5 seconds, and now and then more.
vi.setConfig({ testTimeout: 30_000 })

const SIZE = 40
const CELLS = 48
const run = (water: ReturnType<typeof shallowWater>, seconds: number) => { for (let t = 0; t < seconds; t += 1 / 60) water.advance(1 / 60) }

describe('water that flows', () => {
  it('stays level while nothing moves it, round land too', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x, z) => 3 - Math.hypot(x, z) / 3)
    run(water, 2)
    for (let i = 0; i < water.depth.length; i++) if (water.depth[i]! > 0) expect(Math.abs(water.land[i]! + water.depth[i]!)).toBeLessThan(1e-3)
  })

  it('is still once nothing moves it, on a beach too, until something does', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 5 ? (x - 5) * 0.15 : -3))
    const writers = [
      () => water.push(0, 0, 3, 0.4),
      () => water.displace(0, 0, 2, 4),
      () => water.block(0, 0, 4, 4).remove(),
      () => water.wave('left', 0.4, 2),
      () => water.reset(),
      () => { water.film = water.film * 2 },
      () => { water.gravity = 1.6 },
      // Last: what is filled stays so at every reset after it.
      () => water.fill(-10, 0, 6, 6, 1),
    ]
    expect(water.still).toBe(false)
    for (const write of writers) {
      water.reset()
      run(water, 3)
      expect(water.still).toBe(true)
      write()
      expect(water.still).toBe(false)
    }
    // A film or a gravity that is set as it was is no news.
    const other = shallowWater(SIZE, CELLS, 0, () => -4)
    run(other, 3)
    other.film = other.film * 1
    other.gravity = other.gravity * 1
    expect(other.still).toBe(true)
  })

  it('is not still while a wave is on it', () => {
    const water = shallowWater(SIZE, CELLS, 0, () => -4)
    water.wave('left', 0.4, 2)
    for (let t = 0; t < 8; t++) {
      run(water, 1)
      expect(water.still).toBe(false)
    }
  })

  it('sends a wave across at about the speed of its depth, and away from its side', () => {
    const water = shallowWater(SIZE, CELLS, 0, () => -4)
    water.wave('left', 0.4, 2)
    const crest = () => {
      let best = 0
      for (let x = -SIZE / 2; x < SIZE / 2; x += 0.5) if (water.depth[water.indexOf(x, 0)]! > water.depth[water.indexOf(best, 0)]!) best = x
      return best
    }
    run(water, 1)
    const from = crest()
    run(water, 2)
    const speed = (crest() - from) / 2
    expect(speed).toBeGreaterThan(0.75 * Math.sqrt(9.8 * 4))
    expect(speed).toBeLessThan(1.3 * Math.sqrt(9.8 * 4))
  })

  it('is not spoilt by a number a page left out', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 5 ? NaN : -3))
    water.push(0, 0, 2, NaN)
    water.push(NaN, 0, 2, 1)
    water.push(0, 0, 0, 1)
    water.displace(0, 0, 1, NaN)
    water.wave('left', NaN)
    water.wave('left', 1, NaN)
    run(water, 1)
    expect(water.depth.every(Number.isFinite)).toBe(true)
  })

  it('floods land that was dry, drains, and never breaks', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 5 ? (x - 5) * 0.15 : -3))
    const beach = water.indexOf(9, 0)
    expect(water.depth[beach]).toBe(0)
    water.wave('left', 2.5, 3)
    let most = 0
    for (let k = 0; k < 600; k++) {
      water.advance(1 / 60)
      most = Math.max(most, water.depth[beach]!)
    }
    expect(most).toBeGreaterThan(0.2)
    run(water, 15)
    expect(water.depth[beach]).toBeLessThan(most / 2)
    expect(water.depth.every((d) => Number.isFinite(d) && d >= 0 && d < 20)).toBe(true)
  })

  it('brings a wave of any width in over its side, never on top of an island', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x, z) => 3 - Math.hypot(x, z) / 2)
    const middle = water.indexOf(0, 0)
    const all = () => water.depth.reduce((sum, d) => sum + d, 0)
    const before = all()
    const far = water.indexOf(12, 0)
    const still = water.depth[far]!
    water.wave('left', 2, SIZE / 4)
    run(water, 0.5)
    expect(water.depth[middle]).toBe(0)
    expect(water.depth[far]).toBeCloseTo(still, 2)
    run(water, 1.5)
    expect(all()).toBeGreaterThan(before * 1.03)
  })

  it('takes a floor drawn at the very level of the sea for its bed', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x, z) => Math.max(0, 3 - Math.hypot(x, z)))
    expect(water.depth[water.indexOf(15, 15)]).toBeGreaterThan(0.5)
    expect(water.depth[water.indexOf(0, 0)]).toBe(0)
  })

  // At 60 the depth of the floor is no number that 32 bits hold.
  it.each([SIZE, 60])('leaves no line of shallows where the land goes down from such a floor, in a sea of %d', (size) => {
    const water = shallowWater(size, CELLS, 0, (x, z) => (Math.abs(x) > 12 ? -Math.min(1.2, (Math.abs(x) - 12) * 0.5) : Math.max(0, 3 - Math.hypot(x, z))))
    for (let x = -19; x <= 19; x += 0.5) if (Math.abs(x) > 6) expect(water.depth[water.indexOf(x, 0)], `${x}`).toBeGreaterThan(1)
  })

  it('leaves no film on land that a wave has washed over', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x, z) => 2 - Math.hypot(x, z) / 3)
    water.wave('left', 3, 5)
    let most = 0
    for (let k = 0; k < 600; k++) {
      water.advance(1 / 60)
      most = Math.max(most, water.depth[water.indexOf(0, 0)]!)
    }
    expect(most).toBeGreaterThan(0.1)
    run(water, 15)
    expect(water.depth[water.indexOf(0, 0)]).toBeLessThan(0.01)
  })

  it('adds up two waves over one side, and lets one draw the water down without breaking', () => {
    const highest = (waves: number[]) => {
      const water = shallowWater(SIZE, CELLS, 0, () => -3)
      for (const height of waves) water.wave('left', height, 4)
      let most = 0
      for (let k = 0; k < 180; k++) {
        water.advance(1 / 60)
        for (const d of water.depth) most = Math.max(most, d - 3)
      }
      expect(water.depth.every((d) => Number.isFinite(d) && d >= 0)).toBe(true)
      return most
    }
    expect(highest([0.4, 0.4])).toBeGreaterThan(1.5 * highest([0.4]))
    highest([-5])
  })

  it('goes back to rest', () => {
    const water = shallowWater(SIZE, CELLS, 0, () => -2)
    water.push(0, 0, 3, 2)
    run(water, 0.5)
    water.reset()
    expect([...water.depth].every((d) => d === 2)).toBe(true)
  })

  it('digs no ditch along a beach that comes out of the sea', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => x * 0.05)
    for (let i = 0; i < water.land.length; i++) expect(water.land[i]).toBeCloseTo(water.xOf(i) * 0.05, 5)
  })

  /** A flat sea with one wave coming in, and its surface along the middle after so many seconds more. */
  const seaWith = (height: number, width: number, cells: number, deep = 4) => {
    const water = shallowWater(SIZE, cells, 0, () => -deep)
    water.wave('left', height, width)
    return (seconds: number) => {
      run(water, seconds)
      return Array.from({ length: cells }, (_c, x) => water.depth[(cells / 2) * cells + x]! - deep)
    }
  }

  it('leaves no hole in the sea behind a high wave, and is no higher than was asked', () => {
    const after = seaWith(4, 3, 96)
    after(0.5)
    for (let t = 1; t < 6; t += 0.5) {
      const sea = after(0.5)
      expect(Math.min(...sea)).toBeGreaterThan(-0.5)
      expect(Math.max(...sea)).toBeLessThan(4.4)
    }
  })

  it('holds a flood for as long as the wave that brings it was asked to be', () => {
    const flooded = (width: number, watched: number) => {
      const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 5 ? 0.5 + (x - 5) * 0.05 : -3))
      const village = water.indexOf(10, 0)
      water.wave('left', 2.5, width)
      let seconds = 0
      for (let k = 0; k < watched * 60; k++) {
        water.advance(1 / 60)
        if (water.depth[village]! > 0.3) seconds += 1 / 60
      }
      // It has gone back, but for the wet it leaves.
      expect(water.depth[village]).toBeLessThan(0.1)
      return seconds
    }
    expect(flooded(30, 45)).toBeGreaterThan(1.8 * flooded(4, 30))
  })

  it('brings a wave in whole, from one side of the water to the other', () => {
    const water = shallowWater(SIZE, CELLS, 0, () => -4)
    water.wave('left', 2, 4)
    run(water, 3)
    const highest = (z: number) => Math.max(...Array.from({ length: CELLS }, (_c, x) => water.depth[z * CELLS + x]!)) - 4
    for (const z of [0, 2, CELLS - 1]) expect(highest(z)).toBeGreaterThan(0.95 * highest(CELLS / 2))
  })

  it('brings a long high wave in over a deep sea at its full height, and does not soak it up at the edge', () => {
    // A tsunami as a page asks for it: 12 m, its water 320 m long, over 30 m of sea. The edge it came in over took half of it.
    const water = shallowWater(540, 128, 0, () => -30)
    water.wave('left', 12, 320)
    let highest = 0
    for (let k = 0; k < 20 * 30; k++) {
      water.advance(1 / 30)
      highest = Math.max(highest, water.depth[water.indexOf(-200, 0)]! - 30)
    }
    expect(highest).toBeGreaterThan(10.5)
    expect(highest).toBeLessThan(13.5)
  })

  it('keeps a wave as high as it came in, a long way over a deep sea', () => {
    // It lost nine tenths of its height before it was half way across: the tsunami that faded as it went.
    const water = shallowWater(400, 81, 0, () => -10)
    water.wave('left', 0.5, 20)
    let [near, far] = [0, 0]
    for (let k = 0; k < 40 * 60; k++) {
      water.advance(1 / 60)
      near = Math.max(near, water.depth[water.indexOf(-180, 0)]! - 10)
      far = Math.max(far, water.depth[water.indexOf(120, 0)]! - 10)
    }
    expect(far / near).toBeGreaterThan(0.84)
  })

  it('lets a wave out over the far side and brings little of it back', () => {
    const sea = seaWith(2, 6, CELLS)(14)
    expect(Math.max(...sea.map(Math.abs))).toBeLessThan(0.2)
  })

  it('goes round what is solid, and never through it', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 0 ? 0.4 : -3))
    water.block(8, 0, 4, 6)
    water.wave('left', 2.5, 12)
    const [inside, before, beside] = [water.indexOf(8, 0), water.indexOf(4.5, 0), water.indexOf(8, 8)]
    const most = { before: 0, beside: 0 }
    for (let k = 0; k < 480; k++) {
      water.advance(1 / 60)
      expect(water.depth[inside]).toBe(0)
      most.before = Math.max(most.before, water.depth[before]!)
      most.beside = Math.max(most.beside, water.depth[beside]!)
    }
    expect(most.beside).toBeGreaterThan(0.5)
    expect(most.before).toBeGreaterThan(most.beside)
  })
})

describe('what the water carries', () => {
  const beach = () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 0 ? 0.3 + x * 0.03 : -3))
    const tops = new Float32Array(CELLS * CELLS)
    const carried = carriedBy(water, CELLS, tops)
    const go = (seconds: number) => {
      for (let t = 0; t < seconds; t += 1 / 60) {
        water.advance(1 / 60)
        for (let i = 0; i < tops.length; i++) tops[i] = water.land[i]! + water.depth[i]!
        carried.update(1 / 60)
      }
    }
    return { water, carried, go }
  }

  it('is clear and without foam while the sea is still', () => {
    const { carried, go } = beach()
    go(1)
    expect(Math.max(...carried.foam, ...carried.mud)).toBe(0)
  })

  it('is white at the front of a breaking wave, clear behind it, and muddy once it has run over land', () => {
    const { water, carried, go } = beach()
    water.wave('left', 2.5, 20)
    go(4)
    const front = Array.from({ length: CELLS }, (_c, x) => carried.foam[24 * CELLS + x]!)
    const at = front.indexOf(Math.max(...front))
    expect(front[at]).toBeGreaterThan(0.5)
    expect(front[Math.max(4, at - 14)]).toBeLessThan(0.3)
    expect(carried.mud[water.indexOf(-15, 0)]).toBeLessThan(0.05)
    go(2)
    expect(carried.mud[water.indexOf(8, 0)]).toBeGreaterThan(0.3)
  })
})

describe('the sand of a beach', () => {
  it('stays sand under surf that wets it, and turns to mud where the water on it is deep', () => {
    const silted = (height: number) => {
      const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 0 ? x * 0.005 : -3))
      const tops = new Float32Array(CELLS * CELLS)
      const carried = carriedBy(water, CELLS, tops)
      let [most, wet] = [0, 0]
      water.wave('left', height, 12)
      for (let t = 0; t < 12; t += 1 / 60) {
        water.advance(1 / 60)
        for (let i = 0; i < tops.length; i++) tops[i] = water.land[i]! + water.depth[i]!
        carried.update(1 / 60)
        most = Math.max(most, carried.mud[water.indexOf(3, 0)]!)
        wet = Math.max(wet, water.depth[water.indexOf(3, 0)]!)
      }
      return { most, wet }
    }
    const surf = silted(0.25)
    expect(surf.wet).toBeGreaterThan(0.05)
    expect(surf.most).toBeLessThan(0.3)
    expect(silted(2.5).most).toBeGreaterThan(0.7)
  })
})

describe('a lake that a page fills on a land', () => {
  /** A flat floor with no sea on it, and a lake filled over its western part after the water was made, as a dam page does. */
  const burst = (natural: boolean) => {
    const water = shallowWater(SIZE, CELLS, -10, (x, z) => (Math.max(Math.abs(x), Math.abs(z)) > SIZE / 2 - 3 ? 10 : 0))
    const tops = new Float32Array(CELLS * CELLS)
    const carried = carriedBy(water, CELLS, tops, () => natural)
    water.fill(-SIZE / 4, 0, SIZE / 3, SIZE, 3)
    for (let t = 0; t < 60; t += 1 / 30) {
      water.advance(1 / 30)
      for (let i = 0; i < tops.length; i++) tops[i] = water.land[i]! + water.depth[i]!
      carried.update(1 / 30)
    }
    return { lake: carried.mud[water.indexOf(-SIZE / 3, 0)]!, flood: carried.mud[water.indexOf(SIZE / 8, 0)]! }
  }
  it('is filled again on the ground a town levelled after it, and not once the water has moved', () => {
    let floor = 0
    const water = shallowWater(SIZE, CELLS, -10, () => floor)
    water.fill(0, 0, SIZE / 3, SIZE / 3, 3)
    const at = water.indexOf(0, 0)
    expect(water.depth[at]).toBeCloseTo(3)
    floor = 1
    expect(water.relay()).toBe(true)
    expect(water.land[at]).toBeCloseTo(1)
    expect(water.depth[at]).toBeCloseTo(2)
    expect(water.depth[water.indexOf(SIZE / 3, 0)]).toBe(0)
    // Once more: what it was asked for is kept, not added to.
    floor = 0
    expect(water.relay()).toBe(true)
    expect(water.depth[at]).toBeCloseTo(3)
    water.advance(1 / 60)
    expect(water.relay()).toBe(false)
  })
  it('is clear where it was filled and muddy where it broke out to', () => {
    const { lake, flood } = burst(true)
    expect(lake).toBeLessThan(0.3)
    expect(flood).toBeGreaterThan(0.6)
  })
  it('stays clear without a land: a tank that is let out', () => {
    expect(burst(false).flood).toBeLessThan(0.3)
  })
})

describe('a skin of water on a cliff', () => {
  it('is drawn down in the rock, and a sheet on a gentle slope or deep water is left', () => {
    const depth = new Float32Array([5, 0.2, 0, 5, 0.2, 0, 5, 9, 0])
    const tops = new Float32Array([0, 30, 0, 0, 0.5, 0, 0, 30, 0])
    const hung = new Uint8Array(9)
    offCliffs(3, 2, 0.5, depth, tops, hung)
    expect([tops[1], tops[4], tops[7]]).toEqual([0, 0.5, 30])
    expect(Array.from(hung)).toEqual([0, 1, 0, 0, 0, 0, 0, 0, 0])
  })
  it('is drawn down on a slope that is no cliff too, where it hangs over water that is more than a skin, across a corner as well', () => {
    // 0.6 of a cell over the water at the corner: a mound of water stood up a valley's side to it.
    const depth = new Float32Array([5, 0, 0, 0, 0.05, 0, 0, 0, 0])
    const tops = new Float32Array([0, 9, 9, 9, 1.2, 9, 9, 9, 9])
    const hung = new Uint8Array(9)
    offCliffs(3, 2, 0.5, depth, tops, hung)
    expect([tops[4], hung[4]]).toEqual([0, 1])
  })
  it('goes all the way down where one hangs over another: the upper one was left halfway, and drew the edge beside it up', () => {
    const depth = new Float32Array([0, 0.1, 0, 0, 0.1, 0, 0, 5, 0])
    const tops = new Float32Array([90, 60, 90, 90, 30, 90, 90, 0, 90])
    offCliffs(3, 2, 0.5, depth, tops, new Uint8Array(9))
    expect([tops[1], tops[4], tops[7]]).toEqual([0, 0, 0])
  })
  it('stays where it runs down over more of its own kind, and where it is deep for its fall', () => {
    const film = new Float32Array([0.05, 0, 0, 0, 0.05, 0, 0, 0, 0])
    const deep = new Float32Array([5, 0, 0, 0, 0.4, 0, 0, 0, 0])
    for (const depth of [film, deep]) {
      const tops = new Float32Array([0, 9, 9, 9, 1.2, 9, 9, 9, 9])
      offCliffs(3, 2, 0.5, depth, tops, new Uint8Array(9))
      expect(tops[4]).toBeCloseTo(1.2)
    }
  })
})

describe('a film of water high over dry ground: on the top of a wall, or up a cliff', () => {
  const upOn = (deep: number) => {
    const depth = new Float32Array(9)
    const tops = new Float32Array(9).fill(1)
    ;[depth[4], tops[4]] = [deep, 20 + deep]
    const hung = new Uint8Array(9)
    offCliffs(3, 2, 0.5, depth, tops, hung)
    return [Math.round(tops[4]!), hung[4]]
  }
  it('is drawn inside of what it lies on: it hung down from there to the ground as a sheet', () => {
    expect(upOn(0.1)).toEqual([1, 1])
  })
  it('is left where it is deep enough to run over it', () => {
    expect(upOn(4)).toEqual([24, 0])
  })
})

describe('the stain that a flood leaves', () => {
  it('lies on the land, but not on a slope whose edge is drawn down to the water beside it', () => {
    expect(onLand(3, 3, 2)).toBe(true)
    expect(onLand(2.8, 3, 2)).toBe(true)
    expect(onLand(1, 3, 2)).toBe(false)
    expect(onLand(3.2, 3, 2)).toBe(false)
  })
})

describe('the edge of the water', () => {
  /** A square of 3 by 3 with water in one corner only, and land 30 high everywhere else. */
  const corner = () => {
    const depth = new Float32Array([46, 0, 0, 0, 0, 0, 0, 0, 0])
    const tops = new Float32Array([0, 30, 30, 30, 30, 30, 30, 30, 30])
    runAshore(3, depth, tops, () => [0, 0], () => {})
    return tops
  }

  it('brings every dry point that shares a triangle with water down to it, across the corner too', () => {
    const tops = corner()
    for (const i of [1, 3, 4]) expect(tops[i]).toBe(0)
  })

  it('goes by the lowest water beside it, and not by a skin far up the cliff: their mean stood the water up the rock', () => {
    const depth = new Float32Array([5, 0, 0.1, 5, 0, 0, 5, 0, 0])
    const tops = new Float32Array([4, 30, 36, 5, 30, 40, 4.5, 30, 40])
    runAshore(3, depth, tops, (i) => [0, i === 2 ? 1 : 0.5], (i, _foam, mud) => { if (i === 4) expect(mud).toBe(0.5) }, 5)
    expect(tops[4]).toBeCloseTo(4.5)
    // Beside the skin alone it goes by that.
    expect(tops[5]).toBe(36)
  })

  it('goes on one cell further under the land, or a sheet of it rose from there up the slope, and leaves the land beyond as it is', () => {
    const depth = new Float32Array(25)
    depth[0] = 46
    const tops = new Float32Array(25).fill(30)
    tops[0] = 0
    // Land that lies lower than the water, behind a rise, is not filled up to it.
    tops[10] = -7
    const taken: number[] = []
    runAshore(5, depth, tops, () => [0, 0], (i) => taken.push(i))
    for (const i of [2, 7, 11, 12]) expect(tops[i]).toBe(0)
    expect(tops[10]).toBe(-7)
    for (const i of [3, 15, 18, 24]) expect(tops[i]).toBe(30)
    // Only the first of them is as muddy and as white as the water.
    expect(taken).toEqual([1, 5, 6])
  })
})

describe('the sea round the water', () => {
  it('does not carry a lake that stands on land out beyond its square', () => {
    const water = shallowWater(SIZE, CELLS, 0, () => 2)
    water.fill(0, 0, 200, 200, 5)
    const tops = new Float32Array(CELLS * CELLS)
    for (let i = 0; i < tops.length; i++) tops[i] = water.land[i]! + water.depth[i]!
    expect(water.depth[water.indexOf(SIZE / 2, 0)]).toBeGreaterThan(1)
    const sea = seaRound(SIZE, CELLS, 0, 4, water)
    sea.update(tops, { foam: new Float32Array(CELLS * CELLS), mud: new Float32Array(CELLS * CELLS).fill(1), runs: new Float32Array(CELLS * CELLS * 2), stain: new Float32Array(CELLS * CELLS) })
    const { position, mud } = sea.geometry.attributes
    for (let v = 0; v < position!.count; v++) expect([position!.getY(v), mud!.getX(v)]).toEqual([0, 0])
  })
  it('shows a wave on its way, joined to the edge, and is flat again when it is gone', () => {
    const water = shallowWater(SIZE, CELLS, 0, () => -4)
    const tops = new Float32Array(CELLS * CELLS)
    const carried = carriedBy(water, CELLS, tops)
    const sea = seaRound(SIZE, CELLS, 0, 4, water)
    const at = sea.geometry.attributes.position!
    const highest = (from: (x: number, z: number) => boolean) => {
      let most = 0
      for (let v = 0; v < at.count; v++) if (from(at.getX(v), at.getZ(v))) most = Math.max(most, at.getY(v))
      return most
    }
    const go = (seconds: number) => {
      run(water, seconds)
      for (let i = 0; i < tops.length; i++) tops[i] = water.depth[i]! - 4
      carried.update(1 / 60)
      sea.update(tops, carried)
    }
    water.wave('left', 2, 4)
    go(0.4)
    expect(highest((x) => x < -SIZE / 2 - 1)).toBeGreaterThan(1)
    expect(highest((x) => x > 0)).toBe(0)
    go(2.6)
    for (let v = 0; v < at.count; v++) {
      const [x, z] = [at.getX(v), at.getZ(v)]
      if (Math.max(Math.abs(x), Math.abs(z)) <= SIZE / 2 + 1e-3) expect(at.getY(v)).toBeCloseTo(tops[water.indexOf(x, z)]!, 1)
    }
    go(25)
    expect(highest(() => true)).toBeLessThan(0.1)
  })

  it('has no crease in line with the corners of the square where a wave still comes in and one thrown back goes out', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x > -5 ? 6 : -4))
    const tops = new Float32Array(CELLS * CELLS)
    const carried = carriedBy(water, CELLS, tops)
    const sea = seaRound(SIZE, CELLS, 0, 4, water)
    const at = sea.geometry.attributes.position!
    water.wave('left', 2, 60)
    let steepest = 0
    for (let s = 0; s < 6; s++) {
      run(water, 1)
      for (let i = 0; i < tops.length; i++) tops[i] = water.land[i]! + water.depth[i]!
      carried.update(1 / 60)
      sea.update(tops, carried)
      // What lies beyond the side it comes over, line by line along that side and on past both corners.
      const rows = new Map<number, { z: number; y: number }[]>()
      for (let v = 0; v < at.count; v++) if (at.getX(v) < -SIZE / 2 - 0.01 && Math.abs(at.getZ(v)) < SIZE * 0.8) rows.set(at.getX(v), [...(rows.get(at.getX(v)) ?? []), { z: at.getZ(v), y: at.getY(v) }])
      for (const row of rows.values()) row.sort((p, q) => p.z - q.z).forEach(({ y }, i) => { if (i) steepest = Math.max(steepest, Math.abs(y - row[i - 1]!.y)) })
    }
    expect(steepest).toBeLessThan(0.3)
  })

  it.each([0, 0.4, Math.PI / 4])('lets nothing through a wall thinner than its cells, turned by %s', (turn) => {
    const water = shallowWater(SIZE, CELLS, 0, () => -2)
    water.block(0.1, 0, 0.01, 4 * SIZE, turn)
    water.push(-12, 0, 3, 2)
    for (let k = 0; k < 40; k++) water.advance(0.05)
    // How far a cell lies behind the wall, well clear of the open sides.
    const behind = (i: number) => (water.xOf(i) - 0.1) * Math.cos(turn) - water.zOf(i) * Math.sin(turn)
    let most = 0
    for (let i = 0; i < water.depth.length; i++) if (behind(i) > 2) most = Math.max(most, Math.abs(water.depth[i]! - 2))
    expect(most).toBeLessThan(1e-3)
  })
})

describe('water that a scene of a known scale stands in', () => {
  /** A square of dry land, in units of 20 metres, under as much water everywhere. */
  const flooded = (depth: number, film?: number) => {
    const water = shallowWater(150, CELLS, -0.15, () => 0)
    if (film) water.film = film
    water.depth.fill(depth)
    return water
  }
  const left = (water: ReturnType<typeof flooded>) => water.depth[water.indexOf(0, 0)]!

  it('keeps a flood of 3 metres, which soaked away as a wet film where the size alone says what one is', () => {
    const [blind, told] = [flooded(0.15), flooded(0.15, 0.02)]
    run(blind, 3)
    run(told, 3)
    // A scene that does not say its scale keeps its water too: soaking it away left a flooded village dry in seconds.
    expect(left(blind)).toBeGreaterThan(0.1)
    expect(left(told)).toBeGreaterThan(0.12)
  })

  it('has a town a little above the sea for land, also a flat one, where there is a sea beside it', () => {
    const water = shallowWater(150, CELLS, -0.1, (_x, z) => (z < -40 ? -3 : 0))
    expect(left(water)).toBe(0)
    expect(water.land[water.indexOf(0, 0)]).toBe(0)
  })

  it('still soaks away what is thinner than the film it is told of', () => {
    const water = flooded(0.015, 0.02)
    run(water, 3)
    expect(left(water)).toBeLessThan(0.01)
  })

  it('tells what stands in it its surface between the cells, how it runs, and whether it is a flood', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 0 ? 1 : -3))
    const tops = water.land.map((h, i) => h + water.depth[i]!)
    const runs = new Float32Array(CELLS * CELLS * 2).fill(2)
    const felt = feltIn(water, SIZE, CELLS, tops, runs)
    expect(felt(-10, 3)).toMatchObject({ top: 0, depth: 3, land: -3, runX: 2, runZ: 2, flood: false })
    expect(felt(10, 3)).toMatchObject({ depth: 0, land: 1, flood: false })
    expect(felt(SIZE, 0)).toBeNull()
    water.depth[water.indexOf(10, 3)] = 0.5
    tops[water.indexOf(10, 3)]! += 0.5
    expect(felt(10, 3)!.flood).toBe(true)
    // Half way between two cells the surface is half way between theirs.
    const [i, half] = [water.indexOf(-10, 3), water.cell / 2]
    tops[i + 1] = 1
    expect(felt(water.xOf(i) + half, water.zOf(i))!.top).toBeCloseTo(0.5)
  })

  it('reaches up the face of a cliff beside deep water only as far as it stands, and is no flood above that', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 0 ? 20 : -10))
    const tops = water.land.map((h, i) => h + water.depth[i]!)
    runAshore(CELLS, water.depth, tops, () => [0, 0], () => {})
    const felt = feltIn(water, SIZE, CELLS, tops, new Float32Array(CELLS * CELLS * 2).fill(3))
    const foot = water.xOf(CELLS / 2 - 1)
    const at = (share: number) => felt(foot + share * water.cell, 0)!
    expect(at(0).depth).toBeCloseTo(10)
    expect(at(0.2).depth).toBeCloseTo(4)
    for (const share of [0.4, 0.5, 0.7, 0.9]) expect(at(share)).toMatchObject({ depth: 0, flood: false })
  })

  it('never carries anything faster than such water can run, however thin it is', () => {
    const water = flooded(0.05)
    const felt = feltIn(water, 150, CELLS, water.depth, new Float32Array(CELLS * CELLS * 2).fill(300))
    const { runX, runZ } = felt(0, 0)!
    expect(Math.hypot(runX, runZ)).toBeCloseTo(2 * Math.sqrt(9.8 * 0.05))
  })
})

describe('water of a scene with a world', () => {
  const sum = (field: Float32Array) => field.reduce((all, d) => all + d, 0)
  it('makes room for what lies in it, as a wave, and takes it back', () => {
    const flow = shallowWater(20, 41, 0, () => -2)
    const before = sum(flow.depth)
    flow.displace(0, 0, 2, 3)
    expect((sum(flow.depth) - before) * flow.cell ** 2).toBeCloseTo(3, 2)
    expect(flow.depth[flow.indexOf(0, 0)]!).toBeGreaterThan(2.1)
    expect(flow.depth[flow.indexOf(6, 0)]!).toBe(2)
    for (let i = 0; i < 60; i++) flow.advance(1 / 60)
    expect(flow.depth[flow.indexOf(0, 0)]!).toBeLessThan(2.1)
    flow.displace(0, 0, 2, -100)
    expect(Math.min(...flow.depth)).toBeGreaterThan(0)
  })
  it('puts none on dry land', () => {
    const flow = shallowWater(20, 41, 0, () => 1)
    flow.displace(0, 0, 2, 3)
    expect(sum(flow.depth)).toBe(0)
  })
  it('falls as fast as the world says: under less gravity a wave goes slower', () => {
    const arrives = (gravity: number) => {
      const flow = shallowWater(20, 41, 0, () => -1)
      flow.gravity = gravity
      flow.push(-8, 0, 1, 0.5)
      const [middle, peak] = [flow.indexOf(0, 0), { at: 0, high: 0 }]
      for (let t = 0; t < 10; t += 1 / 60) {
        flow.advance(1 / 60)
        if (flow.depth[middle]! > peak.high) Object.assign(peak, { at: t, high: flow.depth[middle]! })
      }
      return peak.at
    }
    expect(arrives(9.8 / 4) / arrives(9.8)).toBeCloseTo(2, 0)
  })
})

describe('water held back and let go', () => {
  const dry = () => shallowWater(SIZE, CELLS, -1, () => 0)
  /** How much there is on either side of x = 0. */
  const held = (water: ReturnType<typeof shallowWater>) => water.depth.reduce((sum, d, i) => (water.xOf(i) < 0 ? [sum[0]! + d, sum[1]!] : [sum[0]!, sum[1]! + d]), [0, 0])

  it('stands where it is filled, up to a level over dry land, and comes back when all starts again', () => {
    const water = dry()
    water.fill(-10, 0, 10, 10, 2)
    expect(water.depth[water.indexOf(-10, 0)]).toBeCloseTo(2, 5)
    expect(water.depth[water.indexOf(5, 0)]).toBe(0)
    run(water, 2)
    water.reset()
    expect(water.depth[water.indexOf(-10, 0)]).toBeCloseTo(2, 5)
    expect(water.depth[water.indexOf(5, 0)]).toBe(0)
  })

  it('is held by a wall until the wall goes, and then goes on with none lost', () => {
    const water = dry()
    const wall = water.block(0, 0, 0.5, 2 * SIZE)
    water.fill(-10, 0, 20, SIZE, 1)
    run(water, 3)
    const [full, none] = held(water)
    expect(none).toBe(0)
    wall.remove()
    run(water, 3)
    const [left, right] = held(water)
    // What a dam of this height lets go in three seconds (Ritter, 1892) is 0.14 of it.
    expect(right! / full!).toBeGreaterThan(0.115)
    expect(right! / full!).toBeLessThan(0.15)
    expect((left! + right!) / full!).toBeCloseTo(1, 1)
  })

  it('has the walls still standing over one that goes, and starts again with each', () => {
    const water = dry()
    const [a, b] = [water.block(0, 0, 0.5, 2 * SIZE), water.block(0, 0, 0.5, 2 * SIZE)]
    water.fill(-10, 0, 20, SIZE, 1)
    a.remove()
    a.remove()
    run(water, 2)
    expect(held(water)[1]).toBe(0)
    b.remove()
    run(water, 2)
    expect(held(water)[1]).toBeGreaterThan(0)
    water.reset()
    expect(held(water)[1]).toBe(0)
  })

  it('makes no water where the higher of two things on dry ground goes', () => {
    const water = shallowWater(20, 21, 0, () => 5)
    const volume = () => water.depth.reduce((sum, d) => sum + d, 0)
    water.block(0, 0, 3, 3, 0, 9)
    const high = water.block(0, 0, 3, 3, 0, 15)
    high.remove()
    expect(volume()).toBe(0)
  })

  it('lets water that ran over the higher of two things down on the lower, and makes no more of it', () => {
    const water = shallowWater(20, 21, 0, () => 5)
    water.block(0, 0, 3, 3, 0, 9)
    const high = water.block(0, 0, 3, 3, 0, 15)
    const here = water.indexOf(0, 0)
    water.depth[here] = 2
    high.remove()
    expect(water.depth[here]).toBe(2)
  })

  it('does not run off over the edge of the sea it is filled above', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x < 0 ? -2 : 1))
    water.block(0, 0, 0.5, 2 * SIZE)
    water.fill(-10, 0, 20, SIZE, 3)
    run(water, 10)
    expect(water.depth[water.indexOf(-SIZE / 2, 0)]).toBeCloseTo(5, 1)
    expect(water.depth[water.indexOf(-2, 0)]).toBeCloseTo(5, 1)
  })

  it('runs on over the edge of dry land, and does not pile up there as against a wall', () => {
    // The flood of a dam reached the side of the square and filled it from there, like a bath.
    const water = shallowWater(SIZE, CELLS, -5, (x) => -x * 0.05)
    water.fill(-15, 0, 8, SIZE, 3)
    const far = water.indexOf(SIZE / 2, 0)
    let most = 0
    for (let k = 0; k < 40 * 60; k++) {
      water.advance(1 / 60)
      most = Math.max(most, water.depth[far]!)
    }
    expect(most).toBeGreaterThan(0.05)
    expect(water.depth[far]).toBeLessThan(most / 2)
  })

  it('stays in the low fields, soaking in only slowly, and does not leave where the land rises to the edge', () => {
    // A bowl of dry land: what is poured in cannot get out.
    const water = shallowWater(SIZE, CELLS, -5, (x, z) => (Math.hypot(x, z) / 10) ** 2)
    water.fill(0, 0, 12, 12, 2.5)
    const all = () => water.depth.reduce((sum, d) => sum + d, 0)
    const poured = all()
    run(water, 30)
    expect(all()).toBeGreaterThan(poured * 0.7)
    expect(water.depth[water.indexOf(0, 0)]).toBeGreaterThan(0.3)
  })

  it('leaves mud on the land that it has stood on, long after it is gone, and none after Start again', () => {
    const water = shallowWater(SIZE, CELLS, -5, (x) => -x * 0.05)
    const tops = new Float32Array(CELLS * CELLS)
    const carried = carriedBy(water, CELLS, tops)
    water.fill(-15, 0, 8, SIZE, 3)
    const at = water.indexOf(5, 0)
    for (let k = 0; k < 40 * 30; k++) { water.advance(1 / 30); carried.update(1 / 30) }
    water.depth.fill(0)
    carried.update(1)
    expect(carried.stain[at]).toBeGreaterThan(0.5)
    carried.reset()
    expect(carried.stain[at]).toBe(0)
  })

  it('is thick with mud on the land that a sea came over, also where nearly all is sea', () => {
    // An island: a fifth of the square is land, and the wave comes up onto it.
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 12 ? 0.3 : -3))
    const tops = new Float32Array(CELLS * CELLS)
    const carried = carriedBy(water, CELLS, tops)
    water.wave('left', 2.5, 20)
    for (let k = 0; k < 8 * 60; k++) {
      water.advance(1 / 60)
      for (let i = 0; i < tops.length; i++) tops[i] = water.land[i]! + water.depth[i]!
      carried.update(1 / 60)
    }
    const at = water.indexOf(15, 0)
    expect(water.depth[at]).toBeGreaterThan(0.2)
    expect(carried.mud[at]).toBeGreaterThan(0.6)
    // The open sea stays clear.
    expect(carried.mud[water.indexOf(-10, 0)]).toBeLessThan(0.2)
  })

  it('can be poured where the land is dry', () => {
    const water = dry()
    water.push(5, 5, 2, 0.5)
    expect(water.depth[water.indexOf(5, 5)]).toBeGreaterThan(0.3)
    water.push(5, 5, 2, -5)
    expect(water.depth[water.indexOf(5, 5)]).toBe(0)
  })
})
