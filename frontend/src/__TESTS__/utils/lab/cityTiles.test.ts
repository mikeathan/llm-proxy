import { describe, expect, it } from 'vitest'
import { tileOf } from '../../support/mapTile'
import { areaOf, mapSquares, planOf, waterSquares } from '../../../utils/lab/cityTiles'

type Feature = Parameters<typeof tileOf>[0][string][number]
const box = (x: number, y: number, s = 40, t = s): [number, number][] => [[x, y], [x + s, y], [x + s, y + t], [x, y + t]]
const hole = (x: number, y: number, s: number) => box(x, y, s).reverse()

/** The middle of one tile, on the equator, where a tile is 2446 m wide. */
const n = 2 ** 14
const at = { lat: (Math.atan(Math.sinh(Math.PI * (1 - (2 * 8192.5) / n))) * 180) / Math.PI, lon: (8192.5 / n) * 360 - 180 }
const square = { z: 14, x: 8192, y: 8192 }
const read = (layers: Record<string, Feature[]>) => planOf(at, [{ square, body: tileOf(layers) }])

describe('a real place as a plan', () => {
  it('asks for the squares round the point, over the date line too', () => {
    expect(mapSquares(at)).toEqual([square])
    expect(mapSquares({ lat: 0.001, lon: 179.999 }).map((s) => s.x)).toContain(0)
    expect(mapSquares({ lat: 84.9, lon: 0 }).length).toBeLessThanOrEqual(16)
  })

  it('asks further out for the water, on coarser squares, which give nothing else', () => {
    const wide = waterSquares(at)
    expect(wide.every((s) => s.z === 12)).toBe(true)
    expect(wide).toContainEqual({ z: 12, x: 2048, y: 2048 })
    const body = tileOf({ water: [{ type: 3, rings: [box(0, 0, 400)] }], building: [{ type: 3, rings: [box(20, 20)], tags: { render_height: 9 } }], park: [{ type: 3, rings: [box(0, 0, 90)] }] })
    const plan = planOf(at, [{ square: { z: 12, x: 2048, y: 2048 }, body }])
    expect([plan.parts.length, plan.green.length, plan.water.length]).toEqual([0, 0, 1])
    // A square of 9.8 km whose corner lies an eighth of it north and west of the point.
    expect(plan.water[0]![0]![0]).toBeCloseTo(-(9783.9 / 8), -1)
  })

  it('gives outlines in metres from the middle, holes with them, and no name', () => {
    const plan = read({ building: [{ type: 3, rings: [box(2048, 2048, 400), hole(2148, 2148, 100)], tags: { render_height: 30, colour: '#aa5533', name: 'My house' } }] })
    expect(plan.parts).toHaveLength(1)
    const [part] = plan.parts
    expect(part).toMatchObject({ base: 0, height: 30, color: 0xaa5533 })
    expect(part!.rings.map((r) => r.length)).toEqual([8, 8])
    expect(part!.rings[0]!.slice(0, 2)).toEqual([0, 0])
    expect(Math.abs(areaOf(part!.rings[0]!))).toBeCloseTo((400 * 0.597) ** 2, -3)
    expect(JSON.stringify(plan)).not.toContain('house')
  })

  it('reads the ways on foot and on rails, and bare ground, each as what it is, and leaves tunnels out', () => {
    const line = (tags: Record<string, string>): Feature => ({ type: 2, rings: [[[2000, 2048], [2100, 2048]]], tags })
    const { bare, roads } = read({
      transportation: [line({ class: 'path', subclass: 'footway' }), line({ class: 'path', subclass: 'path' }), line({ class: 'track' }), line({ class: 'rail', subclass: 'rail' }), line({ class: 'rail', brunnel: 'tunnel' }), line({ class: 'minor' })],
      landcover: [{ type: 3, rings: [box(2000, 2000)], tags: { class: 'sand' } }, { type: 3, rings: [box(2000, 2000)], tags: { class: 'rock' } }],
    })
    expect([bare!.walks.length, bare!.trails.length, bare!.rails.length, bare!.sand.length, bare!.rock.length, roads.length]).toEqual([1, 2, 1, 1, 1, 1])
  })

  it('takes several buildings of one feature apart', () => {
    expect(read({ building: [{ type: 3, rings: [box(2000, 2000), box(2100, 2000), box(2200, 2000)], tags: { render_height: 9 } }] }).parts).toHaveLength(3)
  })

  it('guesses the heights that are not known from those that are, the same each time', () => {
    const known = Array.from({ length: 10 }, (_v, i): Feature => ({ type: 3, rings: [box(1600 + 100 * i, 2000)], tags: { render_height: 18 } }))
    const layers = { building: [...known, { type: 3 as const, rings: [box(2048, 2200)], tags: { render_height: 5 } }] }
    const height = read(layers).parts.slice(-1)[0]!.height
    expect(height).toBeGreaterThan(12)
    expect(height).toBeLessThan(24)
    expect(read(layers).parts.slice(-1)[0]!.height).toBe(height)
    const [house] = read({ building: [{ type: 3, rings: [box(2048, 2048, 16)], tags: { render_height: 5 } }] }).parts
    expect(house!.height).toBeLessThan(9)
    expect(house!.pitched).toBe(true)
  })

  it('gives a house a ridge though the map has a point too many along its wall, also over each wing, and none to one of another form', () => {
    const tags = { render_height: 5 }
    const house = (ring: [number, number][]) => read({ building: [{ type: 3, rings: [ring], tags }] }).parts[0]!
    const more = house([[2048, 2048], [2056, 2048], [2064, 2048], [2064, 2064], [2048, 2064]])
    expect([more.pitched, more.rings[0]!.length]).toEqual([true, 8])
    expect(house([[2048, 2048], [2064, 2048], [2064, 2056], [2056, 2056], [2056, 2064], [2048, 2064]]).pitched).toBe(true)
    expect(house([[2048, 2048], [2064, 2052], [2068, 2062], [2056, 2070], [2044, 2062]]).pitched).toBeUndefined()
  })

  it('draws a street that goes one way only narrower', () => {
    const road = (tags: object) => read({ transportation: [{ type: 2, rings: [[[2000, 2048], [2100, 2048]]], tags: { class: 'primary', ...tags } }] }).roads[0]!.width
    expect(road({ oneway: 1 })).toBeLessThan(road({}))
    // Of 8 metres or more: narrower ones have no pavement.
    for (const name of ['secondary', 'tertiary', 'minor']) expect(road({ class: name, oneway: 1 })).toBeGreaterThanOrEqual(8)
    expect(road({ class: 'service', oneway: 1 })).toBe(road({ class: 'service' }))
  })

  it('has a building on the edge of two tiles once, and a cut one in two pieces that do not overlap', () => {
    const edge = { lat: at.lat, lon: (8193 / n) * 360 - 180 }
    const two = (left: [number, number][], right: [number, number][]) => planOf(edge, [
      { square, body: tileOf({ building: [{ type: 3, rings: [left], tags: { render_height: 20 } }] }) },
      { square: { ...square, x: 8193 }, body: tileOf({ building: [{ type: 3, rings: [right], tags: { render_height: 20 } }] }) },
    ]).parts
    expect(two(box(4080, 2048, 30), box(-16, 2048, 30))).toHaveLength(1)
    const cut = two(box(3900, 2048, 260, 40), box(-64, 2048, 260, 40))
    expect(cut).toHaveLength(2)
    expect(Math.max(...cut[0]!.rings[0]!.filter((_v, i) => i % 2 === 0))).toBeLessThanOrEqual(0.1)
    expect(Math.min(...cut[1]!.rings[0]!.filter((_v, i) => i % 2 === 0))).toBeGreaterThanOrEqual(-0.1)
  })

  it('takes streets, water and parks, and no tunnel, path or far-off street', () => {
    const line = (y: number): [number, number][] => [[1900, y], [2200, y]]
    const plan = read({
      transportation: [
        { type: 2, rings: [line(2048)], tags: { class: 'primary' } }, { type: 2, rings: [line(2060)], tags: { class: 'primary', brunnel: 'tunnel' } },
        { type: 2, rings: [line(2070)], tags: { class: 'path' } }, { type: 2, rings: [[[0, 0], [90, 0]]], tags: { class: 'minor' } },
      ],
      water: [{ type: 3, rings: [box(1500, 1500, 300)] }], park: [{ type: 3, rings: [box(2500, 2500, 300)] }], landcover: [{ type: 3, rings: [box(1, 1)], tags: { class: 'ice' } }],
    })
    expect(plan.roads).toEqual([{ width: 16, line: expect.any(Array) }])
    expect([plan.water.length, plan.green.length]).toEqual([1, 1])
  })

  it('leaves out what lies nowhere near, whatever a tile says', () => {
    const plan = read({
      transportation: [{ type: 2, rings: [[[2048, 2048], [90_000_000, 2048]]], tags: { class: 'primary' } }],
      water: [{ type: 3, rings: [box(2000, 2000, 90_000_000)] }],
    })
    expect(plan.roads).toEqual([])
    expect(Math.max(...plan.water.flat(2).map(Math.abs))).toBeLessThan(2500)
  })

  it('has no area without an outline, for a park that lies only in the rim a tile shows of its neighbour', () => {
    const plan = read({ park: [{ type: 3, rings: [box(-60, 2048, 40)] }], water: [{ type: 3, rings: [box(4110, 2048, 40)] }] })
    expect([plan.green, plan.water]).toEqual([[], []])
  })

  it('gives an empty plan for an empty tile', () => {
    expect(planOf(at, [{ square, body: new Uint8Array() }]).parts).toEqual([])
  })
})
