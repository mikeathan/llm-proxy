import { describe, expect, it } from 'vitest'
import { argsText, chartPoints, formatNumber, isPanelCard, panelCardId, panelIdOf, parsePanelDef } from '../../domain/panels'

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
