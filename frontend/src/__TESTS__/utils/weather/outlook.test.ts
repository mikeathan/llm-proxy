import { describe, expect, it } from 'vitest'
import { clockOf, degrees, highLow, isWet, outlookOfBrief, outlookSentence, spans, weatherFacts } from '../../../utils/weather/outlook'
import { artParts, horizonPath, hourColumns } from '../../../utils/weather/art'
import type { OutlookDay, OutlookHour } from '../../../types/weather'

const at = (h: number): string => new Date(Date.UTC(2026, 11, 5, h)).toISOString()
const hour = (h: number, over: Partial<OutlookHour> = {}): OutlookHour => ({ time: at(h), condition: 'cloudy', night: false, temperature: 8, rain: 0, ...over })
const run = (rain: number[]): OutlookHour[] => rain.map((r, i) => hour(8 + i, { rain: r }))
const today: OutlookDay = { date: '2026-12-05', condition: 'cloudy', high: 9, low: 3, sunrise: at(8), sunset: at(16) }

describe('outlook', () => {
  it('takes the dark from sunrise and sunset, and from the service only where no sun time is near', () => {
    const view = (days: object[], hours: [string, boolean?][]) => ({ place: 'x', attribution: '', days, hours: hours.map(([time, night]) => ({ time, night, condition: 'showers' })) }) as never
    const sun = (d: string) => ({ date: d, condition: 'showers', sunrise: `${d}T08:21:00Z`, sunset: `${d}T15:52:00Z` })
    const dark = (v: never) => outlookOfBrief(v).hours.map((h) => h.night)
    // The Met Office says night only for clear and partly cloudy codes, so a shower after sunset came as day.
    expect(dark(view([sun('2026-12-26'), sun('2026-12-27')], [['2026-12-26T15:00:00Z'], ['2026-12-26T20:00:00Z'], ['2026-12-27T01:00:00Z'], ['2026-12-27T07:00:00Z'], ['2026-12-27T08:00:00Z']]))).toEqual([false, true, true, true, false])
    expect(dark(view([sun('2026-12-26')], [['2026-12-27T01:00:00Z'], ['2026-12-29T12:00:00Z', true], ['2026-12-29T12:00:00Z']]))).toEqual([true, true, false])
    expect(dark(view([], [['2026-12-26T20:00:00Z', true]]))).toEqual([true])
  })

  it('keeps an unknown value unknown and a measured zero as zero', () => {
    const got = outlookOfBrief({ place: 'x', attribution: '', hours: [{ time: at(8), condition: 'clear', has_temperature: false, temperature: 0, has_rain_chance: true, rain_chance: 0 }] } as never).hours[0]!
    expect(got.temperature).toBeUndefined()
    expect(got.rain).toBe(0)
    expect([degrees(undefined), degrees(-0.4)]).toEqual(['', '0°'])
  })

  it('says when it is wet by the chance, and by the condition when there is no chance', () => {
    expect(isWet(hour(8, { condition: 'rain', rain: 0 }))).toBe(false)
    expect(isWet(hour(8, { condition: 'rain', rain: undefined }))).toBe(true)
  })

  it('joins hours into runs, and splits them at a gap in the clock', () => {
    expect(spans([hour(8), hour(9), hour(11)], () => true).map((s) => [s.from, s.to])).toEqual([[at(8), at(10)], [at(11), at(12)]])
  })

  it('tells the hours in one sentence for each shape of rain', () => {
    const [ten, noon] = [clockOf(at(10)), clockOf(at(12))]
    expect(outlookSentence([])).toBe('')
    expect(outlookSentence([hour(8, { condition: 'unknown', rain: undefined })])).toBe('')
    const said = [run([0, 0, 0, 0]), run([90, 90, 90, 90]), run([90, 90, 0, 0]), run([0, 0, 90, 90]), run([0, 0, 90, 90, 0]), run([90, 0, 90, 0])].map(outlookSentence)
    expect(new Set(said).size).toBe(6)
    expect(said[2]).toContain(ten)
    expect(said[3]).toContain(ten)
    expect(said[4]).toContain(ten)
    expect(said[4]).toContain(noon)
  })

  it('gives a fact only when the service gave what it needs', () => {
    expect(weatherFacts([hour(8)], [])).toEqual([])
    const facts = weatherFacts([hour(8, { rain: 90, wind: 20 }), hour(9, { feelsLike: 2 }), hour(10, { wind: 41 })], [today])
    expect(facts.map((f) => f.key)).toEqual(['feels', 'dry', 'wind', 'sunrise', 'sunset'])
    expect(facts.find((f) => f.key === 'wind')!.value).toBe('41 km/h')
  })

  it('takes the high and low of the day, else of the hours ahead', () => {
    expect(highLow([hour(8)], [today])).toMatch(/9°.*3°/)
    expect(highLow([hour(8), hour(9, { temperature: 5 })], [])).toMatch(/8°.*5°/)
    expect(highLow([hour(8, { temperature: undefined })], [])).toBe('')
  })
})

describe('weather art', () => {
  it('draws the sun by day and the moon by night where the sky shows, and nothing for an unknown hour', () => {
    expect([artParts('clear', false).sun, artParts('clear', true).moon, artParts('showers', true).moon].map(Boolean)).toEqual([true, true, true])
    expect([artParts('cloudy', true).moon, artParts('rain', false).sun]).toEqual([undefined, undefined])
    expect(artParts('unknown', false)).toEqual({})
  })

  it('keeps the sun and the moon clear of the cloud, and puts a second cloud only behind an overcast one', () => {
    const showers = artParts('showers', true)
    expect(showers.moon!.x - 14).toBeGreaterThan(showers.cloud!.x + 59 * showers.cloud!.scale)
    expect(showers.behind).toBeUndefined()
    expect(artParts('cloudy', false).behind).toBeDefined()
  })

  it('draws more drops the more likely the rain', () => {
    const drops = (rain?: number) => artParts('rain', false, rain).rain!.split('M').length - 1
    expect([drops(10), drops(30), drops(50), drops()]).toEqual([2, 3, 5, 3])
  })

  it('shows every hour when there is room and every second one on a phone, and says a word only when it changes', () => {
    const hours = ['showers', 'showers', 'cloudy', 'cloudy', 'rain', 'rain', 'rain', 'rain', 'rain', 'rain', 'rain', 'rain'].map((condition, i) => hour(8 + i, { condition, rain: i ? 10 : 40 }))
    const wide = hourColumns(hours, 900)
    expect(wide).toHaveLength(12)
    expect(wide.map((c) => c.word !== '')).toEqual([true, false, true, false, true, false, false, false, false, false, false, false])
    expect([wide[0]!.chance, wide[1]!.chance]).toEqual(['40%', ''])
    expect(hourColumns(hours, 340)).toHaveLength(6)
    expect(hourColumns([], 340)).toEqual([])
  })

  it('runs one horizon across the whole width, two hill shapes taking turns, ending level with where it began', () => {
    const shapes = (width: number) => horizonPath(width).split('c').slice(1)
    expect([shapes(960).length, shapes(200).length]).toEqual([3, 1])
    expect(shapes(960)[0]).toBe(shapes(960)[2])
    expect(shapes(960)[0]).not.toBe(shapes(960)[1])
    for (const hill of shapes(960)) {
      const n = hill.match(/-?[\d.]+/g)!.map(Number)
      expect([n[4]! + n[8]! + n[12]!, n[5]! + n[9]! + n[13]!]).toEqual([320, 0])
    }
  })
})
