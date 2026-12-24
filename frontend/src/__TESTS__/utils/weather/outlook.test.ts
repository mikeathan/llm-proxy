import { describe, expect, it } from 'vitest'
import { clockOf, degrees, highLow, isWet, outlookOfBrief, outlookSentence, spans, weatherFacts } from '../../../utils/weather/outlook'
import { skyScene } from '../../../utils/weather/skyScene'
import type { OutlookDay, OutlookHour } from '../../../types/weather'

const at = (h: number): string => new Date(Date.UTC(2026, 11, 5, h)).toISOString()
const hour = (h: number, over: Partial<OutlookHour> = {}): OutlookHour => ({ time: at(h), condition: 'cloudy', night: false, temperature: 8, rain: 0, ...over })
const run = (rain: number[]): OutlookHour[] => rain.map((r, i) => hour(8 + i, { rain: r }))
const today: OutlookDay = { date: '2026-12-05', condition: 'cloudy', high: 9, low: 3, sunrise: at(8), sunset: at(16) }

describe('outlook', () => {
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

describe('skyScene', () => {
  it('puts the sun up by day, the moon by night, and nothing in an hour nobody knows', () => {
    expect(skyScene([hour(11, { condition: 'clear' })], [today], 600).sun).toBeDefined()
    const night = skyScene([hour(22, { condition: 'clear', night: true })], [today], 600)
    expect(night.sun).toBeUndefined()
    expect(night.moon).toBeDefined()
    const unknown = skyScene([hour(11, { condition: 'unknown', rain: undefined, temperature: undefined })], [], 600)
    expect([unknown.sun, unknown.clouds.length, unknown.points.length, unknown.bars.length]).toEqual([undefined, 0, 0, 0])
  })

  it('stays inside the box at a phone width and a wide one', () => {
    for (const width of [320, 1100]) {
      const s = skyScene(run([90, 90, 0, 0, 90, 0, 0, 0, 0, 0, 0, 0]), [today], width)
      expect(s.points).toHaveLength(12)
      for (const p of [...s.points, ...s.hours, ...s.bars]) expect(p.x >= 0 && p.x <= width).toBe(true)
    }
  })
})
