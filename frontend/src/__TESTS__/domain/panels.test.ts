import { describe, expect, it } from 'vitest'
import type { PanelPiece } from '../../types/panels'
import { isPictureAddress, readableTime, clampedText, listBars, longTextColumns, meterFraction, numericColumns, readingNumber, textTime, nextSort, sortedRows, argsText, niceTicks, chartGeometry, xLabels, nearestPoint, fixPanelPrompt, askServerPrompt, fixSourcePrompt, isFailing, panelCardCols, formatNumber, isPanelCard, panelCardId, panelIdOf, parsePanelDef, rankWords, pollMs, readingTime, refreshLabel, refreshOf, withRefresh, displayOrder, statColumns, cellText } from '../../domain/panels'
import type { PieceView } from '../../types/panels'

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
  it('keeps how a piece ranks and totals its rows, and drops one that is not of that shape', () => {
    const top = { ...good, pieces: [{ kind: 'table', title: 'Films', tool: 't', path: 'rows', columns: [{ label: 'N', path: 'n' }], sort: '-plays', top: 5 }, { kind: 'number', title: 'Size', tool: 't', path: 'rows', value: 'size', total: 'sum' }] }
    expect(parsePanelDef(top)).toEqual(top)
    for (const bad of [{ sort: 1 }, { top: '5' }, { total: ['sum'] }]) expect(parsePanelDef({ ...good, pieces: [{ ...good.pieces[0], ...bad }] })).toBeNull()
  })
  it('says in words what a piece does with its rows', () => {
    expect(rankWords({ sort: '-play_count', top: 5 })).toBe('largest play_count first, top 5')
    expect(rankWords({ sort: 'name' })).toBe('smallest name first')
    expect(rankWords({ total: 'sum', value: 'size_gb' })).toBe('sum of size_gb')
    expect(rankWords({ total: 'count' })).toBe('count of the rows')
    expect(rankWords({ value: 'x' })).toBe('')
  })
  it('drops what is not a panel', () => {
    expect(parsePanelDef(null)).toBeNull()
    expect(parsePanelDef({ ...good, id: '' })).toBeNull()
    expect(parsePanelDef({ ...good, pieces: [{ ...good.pieces[0], kind: 'html' }] })).toBeNull()
    expect(parsePanelDef({ ...good, pieces: [{ ...good.pieces[0], args: [1] }] })).toBeNull()
    expect(parsePanelDef({ ...good, every: '60' })).toBeNull()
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

describe('adaptive piece shaping', () => {
  it('groups thousands and keeps two decimals', () => {
    expect(readingNumber(1234567.891)).toBe('1,234,567.89')
    expect(readingNumber(42)).toBe('42')
    expect(readingNumber(0.5)).toBe('0.5')
    expect(readingNumber(-1500)).toBe('-1,500')
  })

  it('draws a meter only for a percent between 0 and 100, clamped', () => {
    expect(meterFraction({ unit: '%', number: 37 })).toBe(0.37)
    expect(meterFraction({ unit: '%', number: 140 })).toBe(1)
    expect(meterFraction({ unit: '%', number: -3 })).toBe(0)
    expect(meterFraction({ unit: 'W', number: 37 })).toBeNull()
    expect(meterFraction({ unit: '%' })).toBeNull()
    expect(meterFraction({ unit: '%', number: Number.NaN })).toBeNull()
  })

  it('scales list bars to the largest value, only when every value is a plain number', () => {
    expect(listBars([{ label: 'a', value: '50' }, { label: 'b', value: '25' }, { label: 'c', value: '1,000' }])).toEqual([0.05, 0.025, 1])
    expect(listBars([{ label: 'a', value: '4.7 GB' }, { label: 'b', value: '10 MB' }])).toBeNull()
    expect(listBars([{ label: 'a', value: '5' }, { label: 'b' }])).toBeNull()
    expect(listBars([{ label: 'a', value: '5' }])).toBeNull()
    expect(listBars([{ label: 'a', value: '-5' }, { label: 'b', value: '3' }])).toBeNull()
    expect(listBars([{ label: 'a', value: '0' }, { label: 'b', value: '0' }])).toBeNull()
  })

  it('right-aligns a table column only when every filled cell has a number', () => {
    const rows = [['a', '1', 'x', ''], ['b', '2', '3', '4']]
    const keys = [[null, 1, null, null], [null, 2, 3, 4]]
    expect(numericColumns(rows, keys)).toEqual([false, true, false, true])
    expect(numericColumns(rows, undefined)).toEqual([false, false, false, false])
    expect(numericColumns([], keys)).toEqual([])
  })

  it('finds the table columns that hold long text, and not a time that is drawn short', () => {
    const rows = [['EXAMPLETON RIVERSIDE SUPERSTORE - PETROL FILLING STATION', 'ZZ7 2ZZ', '2026-12-02T09:30:00.000000Z'], ['SAMPLE HILLTOP', 'ZZ8 0ZZ']]
    expect(longTextColumns(rows)).toEqual([true, false, false])
    expect(longTextColumns([])).toEqual([])
  })

  it('clips long text at a word and says so, and leaves short text alone', () => {
    expect(clampedText('short', 20)).toEqual({ text: 'short', clipped: false })
    const long = 'one two three four five six seven eight nine ten'
    const got = clampedText(long, 20)
    expect(got.clipped).toBe(true)
    expect(got.text.length).toBeLessThanOrEqual(21)
    expect(long.startsWith(got.text.replace(/…$/, ''))).toBe(true)
    expect(got.text.endsWith('…')).toBe(true)
  })

  it('reads a text value as a time only when it is a full ISO time', () => {
    expect(textTime('2026-12-05T10:15:00Z')).toBe('2026-12-05T10:15:00.000Z')
    expect(textTime('2026-12-05')).toBeNull()
    expect(textTime('1700000000')).toBeNull()
    expect(textTime('built 2026-12-05T10:15:00Z today')).toBeNull()
    expect(textTime('2026-13-45T99:00:00Z')).toBeNull()
  })
})

describe('readable times', () => {
  it('shows an ISO time as day, month and clock, with the year only when it is not this one', () => {
    const now = new Date('2026-12-05T12:00:00Z')
    const same = readableTime('2026-12-02T09:30:00Z', now)!
    expect(same.text).not.toContain('T')
    expect(same.text).not.toContain('2026')
    expect(same.text).toMatch(/\d/)
    expect(readableTime('2025-03-01T09:30:00Z', now)!.text).toContain('2025')
    expect(same.title).toContain('2026')
  })
  it('leaves anything that is not exactly an ISO time alone', () => {
    expect(readableTime('Heat', new Date())).toBeNull()
    expect(readableTime('2026-12-02', new Date())).toBeNull()
    expect(readableTime('14', new Date())).toBeNull()
    expect(readableTime('', new Date())).toBeNull()
  })
})

describe('how a card reads (P1 of the cards redesign)', () => {
  const piece = (kind: PieceView['kind'], extra: Partial<PieceView> = {}): PieceView => ({ kind, title: kind, ...extra })

  it('puts the readings first, then charts, lists, tables and long text, keeping the saved order inside each group', () => {
    const pieces = [piece('table'), piece('number', { title: 'a' }), piece('chart'), piece('status', { title: 'b' }), piece('text', { value: 'x'.repeat(80) }), piece('list'), piece('text', { title: 'short', value: 'ok' })]
    expect(displayOrder(pieces)).toEqual([1, 3, 6, 2, 5, 0, 4])
  })

  it('splits stats into rows that stay even: no row of one left over', () => {
    expect([1, 2, 3, 4].map(statColumns)).toEqual([1, 2, 3, 4])
    expect([5, 6].map(statColumns)).toEqual([3, 3])
    expect([7, 8, 9].map(statColumns)).toEqual([4, 4, 4])
  })

  it('shows a missing cell as a dash and rounds a long decimal, leaving whole numbers and text as they came', () => {
    expect(cellText('', null)).toBe('—')
    expect(cellText('15.732', 15.732)).toBe('15.73')
    expect(cellText('2024', 2024)).toBe('2024')
    expect(cellText('ZZ8 0ZZ', null)).toBe('ZZ8 0ZZ')
  })
})

describe('a usable chart (P3 of the cards redesign)', () => {
  it('rounds the axis to numbers a person would pick, and covers the data', () => {
    expect(niceTicks(11.16, 13.4)).toEqual({ lo: 10, hi: 14, ticks: [10, 12, 14] })
    expect(niceTicks(5, 16)).toEqual({ lo: 0, hi: 20, ticks: [0, 10, 20] })
    expect(niceTicks(0, 1)).toEqual({ lo: 0, hi: 1, ticks: [0, 0.5, 1] })
  })
  it('gives a flat series a small range around its value instead of dividing by zero', () => {
    const t = niceTicks(4, 4)
    expect(t.lo).toBeLessThan(4)
    expect(t.hi).toBeGreaterThan(4)
    expect(t.ticks).toContain(4)
  })
  it('places each point as a share of the plot, high values at the top, so the end dot and the line agree', () => {
    const g = chartGeometry([{ x: 'a', y: 10 }, { x: 'b', y: 12 }, { x: 'c', y: 14 }])!
    expect(g.xs).toEqual([0, 0.5, 1])
    expect(g.ys).toEqual([1, 0.5, 0])
    expect(g.line).toBe('0,100 50,50 100,0')
    expect(g.area).toBe('0,100 50,50 100,0 100,100 0,100')
    expect(chartGeometry([{ x: 'a', y: 1 }])).toBeNull()
  })
  it('labels the start, middle and end of a time axis, and nothing when x is only the point number', () => {
    const t = ['2026-12-15T17:00:00Z', '2026-12-15T20:00:00Z', '2026-12-16T00:00:00Z'].map((x, y) => ({ x, y }))
    const labels = xLabels(t)!
    expect(labels).toHaveLength(3)
    expect(labels.map((l) => l.at)).toEqual([0, 0.5, 1])
    expect(labels.every((l) => !l.text.includes('T'))).toBe(true)
    expect(xLabels([0, 1, 2].map((x) => ({ x, y: x })))).toBeNull()
    expect(xLabels([{ x: 'a', y: 1 }, { x: 'b', y: 2 }])!.map((l) => l.text)).toEqual(['a', 'b'])
  })
  it('finds the point nearest a position on the plot, and stays inside the series', () => {
    expect(nearestPoint(0.49, 5)).toBe(2)
    expect(nearestPoint(-1, 5)).toBe(0)
    expect(nearestPoint(2, 5)).toBe(4)
    expect(nearestPoint(0.3, 1)).toBe(0)
  })
})

describe('isPictureAddress', () => {
  it.each(['png', 'jpeg', 'gif', 'webp'])('accepts a %s data address', (t) => expect(isPictureAddress(`data:image/${t};base64,AAAA`)).toBe(true))
  it.each(['data:image/svg+xml;base64,AAAA', 'data:text/html;base64,AAAA', 'data:image/png,AAAA', 'http://x/y.png', 'javascript:alert(1)', ''])('refuses %s', (a) => expect(isPictureAddress(a)).toBe(false))
  it('refuses nothing at all', () => expect(isPictureAddress(undefined)).toBe(false))
})
