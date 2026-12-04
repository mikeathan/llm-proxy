import { describe, expect, it } from 'vitest'
import type { PanelPiece } from '../../types/panels'
import { argsText, chartPoints, fixPanelPrompt, askServerPrompt, fixSourcePrompt, isFailing, panelCardCols, formatNumber, isPanelCard, panelCardId, panelIdOf, parsePanelDef, pollMs, readingTime, refreshOf, withRefresh } from '../../domain/panels'

describe('panel card ids', () => {
  it('round-trip and are told apart from shipped cards', () => {
    expect(panelCardId('garden')).toBe('panel-garden')
    expect(panelIdOf('panel-garden')).toBe('garden')
    expect(isPanelCard('panel-garden')).toBe(true)
    expect(isPanelCard('panel-')).toBe(false)
    expect(isPanelCard('reminders')).toBe(false)
  })
})

describe('parsePanelDef', () => {
  const good = { id: 'tv', title: 'TV', every: 60, pieces: [{ kind: 'number', title: 'Power', tool: 'mcp__nh__query', args: { q: 'x' }, path: 'value', unit: 'W' }] }
  it('keeps a panel', () => {
    expect(parsePanelDef(good)).toEqual(good)
  })
  it('drops what is not a panel', () => {
    expect(parsePanelDef(null)).toBeNull()
    expect(parsePanelDef({ ...good, id: '' })).toBeNull()
    expect(parsePanelDef({ ...good, pieces: [{ ...good.pieces[0], kind: 'html' }] })).toBeNull()
    expect(parsePanelDef({ ...good, pieces: [{ ...good.pieces[0], args: [1] }] })).toBeNull()
    expect(parsePanelDef({ ...good, every: '60' })).toBeNull()
  })
})

describe('chartPoints', () => {
  it('spreads x evenly and scales y to the range, high values at the top', () => {
    expect(chartPoints([{ x: 'a', y: 0 }, { x: 'b', y: 10 }, { x: 'c', y: 5 }], 100, 20)).toBe('0,20 50,0 100,10')
  })
  it('puts a flat line in the middle and draws nothing for no points', () => {
    expect(chartPoints([{ x: 1, y: 3 }, { x: 2, y: 3 }], 10, 20)).toBe('0,10 10,10')
    expect(chartPoints([], 10, 10)).toBe('')
  })
})

it('formatNumber keeps whole numbers and rounds the rest', () => {
  expect(formatNumber(42)).toBe('42')
  expect(formatNumber(3.14159)).toBe('3.14')
})

it('argsText shows the exact call compactly, cut when long, and nothing for no arguments', () => {
  expect(argsText({ device: 'TV power socket', metric: 'power' })).toBe('{"device":"TV power socket","metric":"power"}')
  expect(argsText(undefined)).toBe('')
  expect(argsText({})).toBe('')
  const long = argsText({ q: 'x'.repeat(400) })
  expect(long).toHaveLength(160)
  expect(long.endsWith('…')).toBe(true)
})

describe('a panel card refresh', () => {
  it('reads the saved period as the nearest choice, and manual as manual', () => {
    expect(refreshOf({})).toBe(60)
    expect(refreshOf({ every: 30 })).toBe(60)
    expect(refreshOf({ every: 600 })).toBe(900)
    expect(refreshOf({ every: 86400 })).toBe(3600)
    expect(refreshOf({ every: 60, manual: true })).toBe('manual')
  })

  it('writes a choice back, and polls only a panel that is not manual', () => {
    const p = { id: 'tv', title: 'TV', every: 60, pieces: [] }
    expect(withRefresh(p, 'manual')).toMatchObject({ manual: true, every: 60 })
    expect(withRefresh({ ...p, manual: true }, 300)).toMatchObject({ manual: false, every: 300 })
    expect(pollMs({ manual: true })).toBeNull()
    expect(pollMs({ every: 10 })).toBe(30_000)
    expect(pollMs({})).toBe(60_000)
  })
})

describe('readingTime', () => {
  it('reads ISO, seconds and milliseconds, and nothing else', () => {
    expect(readingTime('2026-12-02T17:01:31Z')).toBe('2026-12-02T17:01:31.000Z')
    expect(readingTime('1796230891045')).toBe('2026-12-02T17:01:31.045Z')
    expect(readingTime('1796230891')).toBe('2026-12-02T17:01:31.000Z')
    expect(readingTime('42')).toBeNull()
    expect(readingTime('soon')).toBeNull()
  })
})

describe('panelCardCols', () => {
  const piece = (kind: PanelPiece['kind'], columns = 0): PanelPiece => ({
    kind, title: kind, tool: 'mcp__nodeherder__query_device', columns: columns ? Array.from({ length: columns }, (_, i) => ({ label: `c${i}`, path: `p${i}` })) : undefined,
  })
  it('gives one reading a quarter of the row, so a small number is not lost in a big card', () => {
    expect(panelCardCols({ pieces: [piece('number')] })).toBe(3)
    expect(panelCardCols({ pieces: [piece('status')] })).toBe(3)
  })
  it('grows with the readings, and with buttons', () => {
    expect(panelCardCols({ pieces: [piece('number'), piece('status')] })).toBe(4)
    expect(panelCardCols({ pieces: [piece('number')], actions: [{ label: 'TV off', tool: 'mcp__nodeherder__switch' }] })).toBe(4)
    expect(panelCardCols({ pieces: [piece('number'), piece('number'), piece('text')] })).toBe(6)
    expect(panelCardCols({ pieces: Array.from({ length: 6 }, () => piece('number')) })).toBe(8)
  })
  it('gives a list, a chart or a table half a row, and a wide table more', () => {
    expect(panelCardCols({ pieces: [piece('number'), piece('list')] })).toBe(6)
    expect(panelCardCols({ pieces: [piece('chart')] })).toBe(6)
    expect(panelCardCols({ pieces: [piece('table', 3)] })).toBe(6)
    expect(panelCardCols({ pieces: [piece('table', 5)] })).toBe(8)
  })
  it('is a quarter for a panel not read yet', () => {
    expect(panelCardCols({ pieces: [] })).toBe(3)
  })
})

describe('fixing a panel', () => {
  it('is failing when a piece shows a problem, not when it only kept a reading', () => {
    expect(isFailing({ pieces: [{ kind: 'number', title: 'A', number: 1 }, { kind: 'text', title: 'B', problem: 'nothing at "x"' }] })).toBe(true)
    expect(isFailing({ pieces: [{ kind: 'number', title: 'A', number: 1, kept: 'quiet' }] })).toBe(false)
  })

  it('asks by the saved id, with a clean bounded title and none of the problem text', () => {
    expect(fixPanelPrompt({ id: 'garden', title: '  Garden   humidity ' })).toBe('My "Garden humidity" dashboard card (panel id garden) shows an error. Check what is saved and fix it.')
    expect(fixPanelPrompt({ id: 'x', title: 'y'.repeat(200) })).toContain('y'.repeat(60) + '"')
    expect(fixPanelPrompt({ id: 'x', title: 'y'.repeat(200) })).not.toContain('y'.repeat(61))
  })

  it('asks about a server by name and for what to change, with no problem text', () => {
    expect(askServerPrompt({ name: ' files ' })).toBe('My "files" MCP server is not working. Check what is saved and tell me what to change.')
  })

  it('asks about a source by its saved name and read, bounded, with no problem text', () => {
    expect(fixSourcePrompt({ name: 'jellyfin' }, 'movies')).toBe('My "jellyfin" HTTP source, read "movies" failed its test. Check what is saved and fix it.')
    expect(fixSourcePrompt({ name: 'jellyfin' }, '')).toBe('My "jellyfin" HTTP source failed its test. Check what is saved and fix it.')
    expect(fixSourcePrompt({ name: 'z'.repeat(200) }, 'r')).not.toContain('z'.repeat(61))
  })
})
