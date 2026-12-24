import { describe, expect, it } from 'vitest'
import { bearingTo, boundsAround, metersBetween, osmLink, placeKey, ringAround } from '../../../utils/places/geo'
import { formatDistance } from '../../../utils/format/distance'

const EIFFEL = { lat: 48.8584, lon: 2.2945 }
const NOTRE_DAME = { lat: 48.853, lon: 2.3499 }

describe('places geometry', () => {
  it('measures the way between two landmarks', () => {
    expect(metersBetween(EIFFEL, NOTRE_DAME)).toBeGreaterThan(4050)
    expect(metersBetween(EIFFEL, NOTRE_DAME)).toBeLessThan(4130)
    expect(metersBetween(EIFFEL, EIFFEL)).toBe(0)
  })

  it.each([[{ lat: 49, lon: 2.2945 }, 0], [{ lat: 48.8584, lon: 2.3 }, 90], [{ lat: 48, lon: 2.2945 }, 180], [{ lat: 48.8584, lon: 2.28 }, 270]])('points at %o', (to, bearing) => {
    expect(Math.abs(bearingTo(EIFFEL, to) - bearing)).toBeLessThan(0.1)
  })

  it('takes the short way over the date line', () => {
    expect(metersBetween({ lat: 0, lon: 179.99 }, { lat: 0, lon: -179.99 })).toBeLessThan(2300)
    expect(bearingTo({ lat: 0, lon: 179.99 }, { lat: 0, lon: -179.99 })).toBeCloseTo(90)
  })

  it('draws a closed ring whose every point is as far as was asked', () => {
    const ring = ringAround(EIFFEL, 1500)
    expect(ring[0]).toEqual(ring[ring.length - 1])
    for (const [lon, lat] of ring) expect(metersBetween(EIFFEL, { lat, lon })).toBeCloseTo(1500, 0)
  })

  it('bounds the circle from south-west to north-east', () => {
    const [[west, south], [east, north]] = boundsAround(EIFFEL, 1500)
    expect(west).toBeLessThan(EIFFEL.lon)
    expect(east).toBeGreaterThan(EIFFEL.lon)
    expect(south).toBeLessThan(EIFFEL.lat)
    expect(north).toBeGreaterThan(EIFFEL.lat)
  })

  it('links only an id that is one of OpenStreetMap', () => {
    expect(osmLink('n12')).toBe('https://www.openstreetmap.org/node/12')
    expect(osmLink('w5')).toBe('https://www.openstreetmap.org/way/5')
    expect(osmLink('r7')).toBe('https://www.openstreetmap.org/relation/7')
    for (const bad of [undefined, '', 'x1', 'n', 'n1/../../evil', 'javascript:alert(1)']) expect(osmLink(bad)).toBeNull()
  })

  it('tells two places with one id apart', () => {
    const p = { id: 'n1', name: 'A', type: 'cafe', meters: 1, direction: 'north', lat: 0, lon: 0 }
    expect(placeKey(p, 0)).not.toBe(placeKey(p, 1))
  })
})

describe('formatDistance', () => {
  it.each([[0, '0 m'], [4, '0 m'], [236, '240 m'], [994, '990 m'], [995, '1.0 km'], [1500, '1.5 km'], [12345, '12.3 km']])('%d m reads %s', (m, words) => {
    expect(formatDistance(m)).toBe(words)
  })
})
