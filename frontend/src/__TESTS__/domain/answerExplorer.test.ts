import { describe, expect, it } from 'vitest'
import { searchAnswer, shortText, tableShape, unitOf } from '../../domain/answerExplorer'

// A Garmin-shaped answer: a week of daily summaries (plan panels-redesign-and-read-explorer, F1).
const week = Array.from({ length: 7 }, (_, i) => ({
  calendarDate: `2026-12-${10 + i}`,
  totalSteps: 1000 * i,
  restingHeartRate: 50 + i,
  sleepingSeconds: 25000,
  heartRateZones: [{ zone: 1 }],
}))

describe('searchAnswer', () => {
  it('finds values by key or by value, with the path to pick them', () => {
    const hits = searchAnswer({ days: week }, 'heart', 'answer')
    expect(hits.map((h) => h.path)).toContain('answer.days[0].restingHeartRate')
    expect(hits.every((h) => /heart/i.test(h.key) || /heart/i.test(h.text))).toBe(true)
    expect(searchAnswer(week, '2026-12-12').map((h) => h.path)).toEqual(['[2].calendarDate'])
  })
  it('finds nothing for an empty question and stops at its bound', () => {
    expect(searchAnswer(week, '  ')).toEqual([])
    const many = Array.from({ length: 2000 }, (_, i) => ({ n: i }))
    expect(searchAnswer(many, 'n').length).toBeLessThanOrEqual(100)
  })
})

describe('tableShape', () => {
  it('draws a list of objects as columns of their plain values', () => {
    expect(tableShape(week)).toEqual({ columns: ['calendarDate', 'totalSteps', 'restingHeartRate', 'sleepingSeconds'], rows: 7 })
  })
  it('draws nothing else as a table', () => {
    expect(tableShape([1, 2, 3])).toBeNull()
    expect(tableShape([])).toBeNull()
    expect(tableShape({ a: 1 })).toBeNull()
  })
})

describe('unitOf', () => {
  it('suggests the unit a key names, only from the units a card knows', () => {
    expect(unitOf('answer[0].sleepingSeconds')).toBe('s')
    expect(unitOf('durationInMilliseconds')).toBe('ms')
    expect(unitOf('uptime_ms')).toBe('ms')
    expect(unitOf('activeMinutes')).toBe('min')
    expect(unitOf('totalBytes')).toBe('B')
    expect(unitOf('Items')).toBe('')
    expect(unitOf('totalSteps')).toBe('')
  })
})

describe('shortText', () => {
  it('writes a value as short text', () => {
    expect(shortText('abc', 10)).toBe('"abc"')
    expect(shortText(12, 10)).toBe('12')
    expect(shortText('x'.repeat(20), 10)).toBe('"xxxxxxxx…')
  })
})
