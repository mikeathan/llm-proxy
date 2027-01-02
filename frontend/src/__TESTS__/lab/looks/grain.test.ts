import { describe, expect, it } from 'vitest'
import type { DataTexture } from 'three'
import { grainOf, photosOf, packedGrain } from '../../../lab/looks/grain'
import { surface } from '../../../lab/looks/surfaces'

const SIDE = 64
/** A grey picture: dim on one half and light on the other, with fine dots over both. */
const picture = () => {
  const data = new Uint8ClampedArray(SIDE * SIDE * 4)
  for (let i = 0; i < SIDE * SIDE; i++) data.fill((i % SIDE < SIDE / 2 ? 80 : 120) + ((i * 7) % 5) * 3, i * 4, i * 4 + 3)
  return data
}
const mean = (a: Float32Array) => a.reduce((s, v) => s + v, 0) / a.length
const spread = (a: Float32Array) => Math.sqrt(a.reduce((s, v) => s + (v - mean(a)) ** 2, 0) / a.length)

describe('the grain of a photograph', () => {
  it('leaves what it is laid on as bright as it was, and varies it by the asked-for amount', () => {
    const grain = grainOf(picture(), SIDE, 0.08)
    expect(mean(grain)).toBeCloseTo(1, 2)
    expect(spread(grain)).toBeCloseTo(0.08, 2)
  })

  it('drops the broad patches, which would show where it repeats', () => {
    const grain = grainOf(picture(), SIDE, 0.08)
    const column = (x: number) => { let s = 0; for (let y = 0; y < SIDE; y++) s += grain[y * SIDE + x]!; return s / SIDE }
    expect(Math.abs(column(SIDE / 4) - column((3 * SIDE) / 4))).toBeLessThan(0.03)
  })

  it('lets no speck stand out far above the rest', () => {
    const data = picture()
    data.fill(255, 4 * (SIDE * 20 + 10), 4 * (SIDE * 20 + 10) + 3)
    expect(Math.max(...grainOf(data, SIDE, 0.08))).toBeLessThan(1 + 0.08 * 3.5)
  })

  it('makes nothing of a picture of one colour', () => {
    const flat = new Uint8ClampedArray(SIDE * SIDE * 4).fill(90)
    expect(grainOf(flat, SIDE, 0.08).every((v) => v === 1)).toBe(true)
  })
})

describe('the photographs', () => {
  const read = () => grainOf(picture(), SIDE, 0.08)

  it('change nothing until one is read, and then reach who asked before and after', () => {
    let arrive = (_: Float32Array) => {}
    const photos = photosOf(SIDE, (_name, done) => { arrive = done })
    const texture = photos.texture('stone')
    expect(new Set(texture.image.data as Uint8Array)).toEqual(new Set([128]))
    const seen: number[] = []
    photos.when('stone', () => seen.push(1))
    const before = texture.version
    arrive(read())
    photos.when('stone', () => seen.push(2))
    expect(seen).toEqual([1, 2])
    expect(texture.version).toBeGreaterThan(before)
    expect(new Set(texture.image.data as Uint8Array).size).toBeGreaterThan(4)
  })

  it('are each read once, and one that cannot be read changes nothing', () => {
    let reads = 0
    const photos = photosOf(SIDE, () => { reads++ })
    photos.texture('wood')
    photos.when('wood', () => { throw new Error('nothing was read') })
    expect(reads).toBe(1)
  })
})

describe('the grain of four materials in one picture', () => {
  it('has each in a channel of its own, is one picture for all, and changes nothing until it has been read', () => {
    const arrive = new Map<string, (grain: Float32Array) => void>()
    Object.assign(globalThis, { labPhotos: photosOf(2, (name, done) => { arrive.set(name, done) }) })
    try {
      const pack = packedGrain('ground')
      const bytes = pack.image.data as Uint8Array
      expect(Array.from(bytes)).toEqual(Array(16).fill(128))
      arrive.get('stone')!(Float32Array.from([1.5, 1, 1, 0.5]))
      expect([bytes[2], bytes[14], bytes[0], bytes[3]]).toEqual([192, 64, 128, 128])
      expect(packedGrain('ground')).toBe(pack)
      expect(packedGrain('wall')).not.toBe(pack)
    } finally {
      for (const name of ['labPhotos', 'labPacks']) delete (globalThis as Record<string, unknown>)[name]
    }
  })
})

describe('a ready surface and its photograph', () => {
  it('is painted again when the photograph has been read, copies of it too', () => {
    let arrive = (_: Float32Array) => {}
    Object.assign(globalThis, { labPhotos: photosOf(256, (_name, done) => { arrive = done }) })
    try {
      const [once, often] = [surface('wood', { color: '#808080' }), surface('wood', { color: '#808080', repeat: 2 })]
      const bytes = () => Uint8Array.from((once.map as DataTexture).image.data as Uint8Array)
      const [before, mine, relief] = [bytes(), often.map!.version, once.normalMap!.version]
      arrive(Float32Array.from({ length: 256 * 256 }, (_v, i) => (i % 2 ? 1.1 : 0.9)))
      expect(bytes()).not.toEqual(before)
      expect(often.map!.version).toBeGreaterThan(mine)
      expect(once.normalMap!.version).toBeGreaterThan(relief)
    } finally {
      delete (globalThis as { labPhotos?: unknown }).labPhotos
    }
  })
})
