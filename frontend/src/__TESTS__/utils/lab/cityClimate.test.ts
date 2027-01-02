import { describe, expect, it } from 'vitest'
import { climateAt } from '../../../utils/lab/cityClimate'

const at = (lat: number, lon: number, high = 0) => climateAt({ lat, lon }, high)

describe('the climate of a real place', () => {
  it.each([
    ['London', 51.5, -0.1, 'meadow'], ['Edinburgh', 55.95, -3.2, 'meadow'], ['New York', 40.7, -74, 'meadow'], ['Tokyo', 35.7, 139.7, 'meadow'], ['Munich', 48.1, 11.6, 'meadow'], ['Wellington', -41.3, 174.8, 'meadow'],
    ['Santorini', 36.4, 25.4, 'mediterranean'], ['Rome', 41.9, 12.5, 'mediterranean'], ['Nice', 43.7, 7.3, 'mediterranean'], ['Los Angeles', 34.05, -118.24, 'mediterranean'], ['Cape Town', -33.9, 18.4, 'mediterranean'],
    ['Cairo', 30.04, 31.2, 'desert'], ['Dubai', 25.2, 55.3, 'desert'], ['Las Vegas', 36.2, -115.1, 'desert'], ['Lima', -12, -77, 'desert'], ['Alice Springs', -23.7, 133.9, 'desert'],
    ['Singapore', 1.35, 103.8, 'tropical'], ['Rio', -22.9, -43.2, 'tropical'], ['Miami', 25.8, -80.2, 'tropical'], ['Lagos', 6.5, 3.4, 'tropical'], ['Honolulu', 21.3, -157.9, 'tropical'],
    ['Delhi', 28.6, 77.2, 'savanna'], ['Harare', -17.8, 31, 'savanna'], ['Brasilia', -15.8, -47.9, 'savanna'],
    ['Oslo', 59.9, 10.7, 'boreal'], ['Anchorage', 61.2, -149.9, 'boreal'], ['Novosibirsk', 55, 82.9, 'boreal'], ['Longyearbyen', 78.2, 15.6, 'snow'],
  ])('%s', (_name, lat, lon, climate) => { expect(at(lat, lon).climate).toBe(climate) })

  it('is mild high up in the warm belt', () => {
    expect(at(-0.2, -78.5, 2850).climate).toBe('meadow')
    expect(at(-0.2, -78.5, 0).climate).toBe('tropical')
  })
  it('knows where roofs are flat', () => {
    expect([at(36.4, 25.4).flat, at(41.9, 12.5).flat, at(30, 31.2).flat, at(51.5, 0).flat]).toEqual([true, false, true, false])
  })
})
