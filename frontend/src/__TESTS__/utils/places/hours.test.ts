import { describe, expect, it } from 'vitest'
import { hoursLines, openWords } from '../../../utils/places/hours'
import { directionsLink, googleSatelliteLink, pointFrom, searchReach, worthSearching } from '../../../utils/places/geo'

describe('opening hours in words', () => {
  it('writes each part on a line, with the days as people write them', () => {
    expect(hoursLines('Mo-Fr 09:00-12:00,13:00-17:00; Sa 10:00-14:00; PH off')).toEqual(['Mon-Fri 09:00-12:00, 13:00-17:00', 'Sat 10:00-14:00', 'Public holidays closed'])
    expect(hoursLines('24/7')).toEqual(['Always open'])
  })
  it('says what comes next', () => {
    expect(openWords({ open: true, until: '17:00' })).toBe('Open until 17:00')
    expect(openWords({ open: true })).toBe('Open')
    expect(openWords({ open: false, until: 'Mon 09:00' })).toBe('Closed, opens Mon 09:00')
    expect(openWords({ open: false })).toBe('Closed')
  })
})

describe('searching what is in sight', () => {
  const at = { lat: 51.5, lon: -0.1 }
  it('is offered once the map was moved or zoomed enough, and not for half the world', () => {
    expect(worthSearching(at, 1500, { at, meters: 1600 })).toBe(false)
    expect(worthSearching(at, 1500, { at: { lat: 51.51, lon: -0.1 }, meters: 1600 })).toBe(true)
    expect(worthSearching(at, 1500, { at, meters: 4000 })).toBe(true)
    expect(worthSearching(at, 1500, { at, meters: 300 })).toBe(true)
    expect(worthSearching(null, 1500, { at, meters: 2_000_000 })).toBe(false)
    expect(worthSearching(null, 1500, { at, meters: 900 })).toBe(true)
  })
  it('stays within what a search takes', () => {
    expect([searchReach(40, 5000), searchReach(1234, 5000), searchReach(9999, 5000)]).toEqual([200, 1200, 5000])
  })
})

describe('typed coordinates', () => {
  it('reads latitude and longitude, and nothing that is neither', () => {
    expect(pointFrom('51.5007, -0.1246')).toEqual({ lat: 51.5007, lon: -0.1246 })
    expect(pointFrom(' 51.5 -0.12 ')).toEqual({ lat: 51.5, lon: -0.12 })
    for (const wrong of ['', 'Paris', '51.5', '95, 10', '10, 190', '1,2,3', '515']) expect(pointFrom(wrong), wrong).toBeNull()
  })
  it('makes a link to the way there', () => {
    expect(directionsLink({ lat: 51.5, lon: -0.1 })).toBe('https://www.openstreetmap.org/directions?to=51.50000%2C-0.10000')
    expect(googleSatelliteLink({ at: { lat: 51.5, lon: -0.1 }, zoom: 15.4 })).toBe('https://www.google.com/maps/@?api=1&map_action=map&center=51.50000%2C-0.10000&zoom=16&basemap=satellite')
  })
})
