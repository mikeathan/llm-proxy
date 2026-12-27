import { describe, it, expect } from 'vitest'
import { formatContrastRatio, formatCost, formatMegabytes, formatMemoryUsage, formatPercent, formatTokenCount, formatTokenRate, formatFigure } from '../../../utils/format/units'
import { asUtc, formatAbsoluteTime, formatDuration, formatElapsedSeconds, formatRelativeTime } from '../../../utils/format/time'

describe('D24 formatters', () => {
  it.each([
    [0, '0'],
    [999, '999'],
    [1_500, '1.5K'],
    [334_100_000, '334.1M'],
    [2_000_000_000, '2.0B'],
  ])('formatTokenCount(%d) → %s', (n, out) => {
    expect(formatTokenCount(n)).toBe(out)
  })

  it.each([
    [0.00123, '$0.00123'],
    [0.5, '$0.5000'],
    [12.3456789, '$12.3457'],
  ])('formatCost(%d) → %s', (usd, out) => {
    expect(formatCost(usd)).toBe(out)
  })

  it.each([
    [340, '340ms'],
    [8403, '8.4s'],
    [59_940, '59.9s'],
    [59_999, '1m 0s'],
    [359_700, '6m 0s'],
    [3_599_800, '1h 0m'],
    [125_000, '2m 5s'],
    [11_220_000, '3h 7m'],
  ])('formatDuration(%d ms) → %s', (ms, out) => {
    expect(formatDuration(ms)).toBe(out)
  })

  it('formats relative time in the user locale, against a given now', () => {
    const now = Date.parse('2026-09-28T12:00:00Z')
    expect(formatRelativeTime('2026-09-28T11:55:00Z', now, 'en')).toBe('5 minutes ago')
    expect(formatRelativeTime('2026-09-28T11:59:58Z', now, 'en')).toBe('now')
    expect(formatRelativeTime('2026-09-26T12:00:00Z', now, 'en')).toBe('2 days ago')
  })

  it('formats absolute time with date and time in the given zone', () => {
    expect(formatAbsoluteTime('2026-09-28T12:00:00Z', 'en-GB', 'UTC')).toBe('28 Sept 2026, 12:00')
  })

  it('reads zone-less stored timestamps as UTC, leaving zoned ones alone', () => {
    expect(asUtc('2026-09-29 10:00:00')).toBe('2026-09-29 10:00:00Z')
    expect(asUtc('2026-09-29T10:00:00Z')).toBe('2026-09-29T10:00:00Z')
    expect(asUtc('2026-09-29T10:00:00+03:00')).toBe('2026-09-29T10:00:00+03:00')
  })
})

describe('formatContrastRatio', () => {
  it('shows two decimals and the ratio sign', () => {
    expect(formatContrastRatio(4.5)).toBe('4.50:1')
    expect(formatContrastRatio(21)).toBe('21.00:1')
    expect(formatContrastRatio(1.3149)).toBe('1.31:1')
  })
})

describe('host stat formatters', () => {
  it('formatPercent keeps one decimal and the sign', () => {
    expect(formatPercent(0.2)).toBe('0.2%')
    expect(formatPercent(14.27)).toBe('14.3%')
    expect(formatPercent(100)).toBe('100.0%')
  })

  it('formatTokenRate keeps one decimal', () => {
    expect(formatTokenRate(33.24)).toBe('33.2')
    expect(formatTokenRate(0)).toBe('0.0')
  })

  it('formatMemoryUsage shows used / total in GB', () => {
    expect(formatMemoryUsage(7475.2, 47923.2)).toBe('7.3 / 46.8 GB')
    expect(formatMemoryUsage(16281.6, 16384)).toBe('15.9 / 16.0 GB')
  })
})

describe('formatElapsedSeconds', () => {
  it.each([
    [0, '0s'],
    [42, '42s'],
    [65, '1m 5s'],
    [3725, '1h 2m'],
  ])('%d s → %s', (seconds, out) => {
    expect(formatElapsedSeconds(seconds)).toBe(out)
  })
})

describe('formatMegabytes', () => {
  it.each([
    [0, '0 MB'],
    [48.2, '48 MB'],
    [512, '512 MB'],
    [1024, '1.0 GB'],
    [20480, '20.0 GB'],
  ])('%d MB → %s', (mb, out) => {
    expect(formatMegabytes(mb)).toBe(out)
  })
})

describe('formatFigure', () => {
  it('has as many decimals as the steps of the value', () => {
    expect(formatFigure(12, 1)).toBe('12')
    expect(formatFigure(0.3, 0.05)).toBe('0.30')
    expect(formatFigure(0.1 + 0.2, 0.1)).toBe('0.3')
    expect(formatFigure(0.0000012, 1e-7)).toBe('0.000001')
    expect(formatFigure(250, 50)).toBe('250')
  })
})
