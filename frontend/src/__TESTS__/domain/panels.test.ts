import { describe, expect, it } from 'vitest'
import type { PanelPiece } from '../../types/panels'
import { nextSort, sortedRows, argsText, chartPoints, fixPanelPrompt, askServerPrompt, fixSourcePrompt, isFailing, panelCardCols, formatNumber, isPanelCard, panelCardId, panelIdOf, parsePanelDef, pollMs, readingTime, refreshLabel, refreshOf, withRefresh } from '../../domain/panels'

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
  it('reads the saved period as it is (within what the server allows), and manual as manual', () => {
    expect(refreshOf({})).toBe(60)
    expect(refreshOf({ every: 30 })).toBe(30)
    expect(refreshOf({ every: 600 })).toBe(600)
    expect(refreshOf({ every: 86400 })).toBe(86400)
    expect(refreshOf({ every: 10 })).toBe(30)
    expect(refreshOf({ every: 999999 })).toBe(86400)
    expect(refreshOf({ every: 60, manual: true })).toBe('manual')
  })

  it('says any period plainly', () => {
    expect([30, 60, 120, 300, 1800, 3600, 7200, 21600, 86400, 172800, 90].map(refreshLabel)).toEqual([
      'Every 30 seconds', 'Every minute', 'Every 2 minutes', 'Every 5 minutes', 'Every 30 minutes', 'Every hour', 'Every 2 hours', 'Every 6 hours', 'Once a day', 'Every 2 days', 'Every 90 seconds',
    ])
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

describe('sorting a table', () => {
  const rows = [['Film 10', '1h 29m', '2009'], ['Film 2', '45s', ''], ['Alpha', '', '2017'], ['Film 1', '2h', '2001']]
  const keys = [[null, 5393, 2009], [null, 45, null], [null, null, 2017], [null, 7200, 2001]]
  const names = (order: number[], col = 0) => order.map((i) => rows[i]![col])

  it('cycles ascending, descending, then the order it came in', () => {
    const a = nextSort(undefined, 1)
    expect(a).toEqual({ col: 1, dir: 'asc' })
    expect(nextSort(a, 1)).toEqual({ col: 1, dir: 'desc' })
    expect(nextSort({ col: 1, dir: 'desc' }, 1)).toBeUndefined()
    expect(nextSort({ col: 1, dir: 'desc' }, 2)).toEqual({ col: 2, dir: 'asc' })
  })
  it('sorts a time column by its number, not its text (45s before 1h 29m)', () => {
    expect(names(sortedRows(rows, keys, { col: 1, dir: 'asc' }), 1)).toEqual(['45s', '1h 29m', '2h', ''])
    expect(names(sortedRows(rows, keys, { col: 1, dir: 'desc' }), 1)).toEqual(['2h', '1h 29m', '45s', ''])
  })
  it('sorts text with its numbers in order, and keeps an empty cell last either way', () => {
    expect(names(sortedRows(rows, keys, { col: 0, dir: 'asc' }))).toEqual(['Alpha', 'Film 1', 'Film 2', 'Film 10'])
    expect(sortedRows(rows, keys, { col: 2, dir: 'asc' })[3]).toBe(1)
    expect(sortedRows(rows, keys, { col: 2, dir: 'desc' })[3]).toBe(1)
  })
  it('leaves the order alone with no sort', () => {
    expect(sortedRows(rows, keys, undefined)).toEqual([0, 1, 2, 3])
  })
})
