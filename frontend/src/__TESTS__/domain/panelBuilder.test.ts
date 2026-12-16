import { describe, expect, it } from 'vitest'
import { columnPiece, offersOf, originsOf, panelHealth, pieceOf } from '../../domain/panelBuilder'
import type { HttpSource, PanelDef, PanelView } from '../../types/panels'

const garmin = (over: Partial<HttpSource> = {}): HttpSource => ({
  name: 'garmin', url: 'https://x', host: 'x', enabled: true, auth_kind: 'exchange', has_secret: true, tool: 'source__garmin',
  reads: [{ name: 'today', path: '/t' }, { name: 'week', path: '/w', fields: [{ label: 'Steps', path: '[0].totalSteps' }] }],
  ...over,
})

describe('pieceOf', () => {
  it('makes a piece that reads the answer itself, labelled and with its unit', () => {
    expect(pieceOf('source__garmin', 'week', 'answer[6].sleepingSeconds', 25000)).toEqual({
      kind: 'number', title: 'Sleeping seconds', tool: 'source__garmin', args: { read: 'week' }, path: 'answer[6].sleepingSeconds', unit: 's',
    })
    expect(pieceOf('source__garmin', 'today', 'answer.status', 'good').kind).toBe('text')
    expect(pieceOf('source__garmin', 'today', 'answer.online', true).kind).toBe('status')
  })
  it('makes a chart or a list from a table column', () => {
    expect(columnPiece('source__garmin', 'week', { list: 'answer', column: 'totalSteps', as: 'chart', x: 'calendarDate' })).toEqual({
      kind: 'chart', title: 'Total steps', tool: 'source__garmin', args: { read: 'week' }, path: 'answer', x: 'calendarDate', value: 'totalSteps',
    })
    expect(columnPiece('mcp__x', '', { list: 'answer.items', column: 'name', as: 'list' })).toEqual({
      kind: 'list', title: 'Name', tool: 'mcp__x', path: 'answer.items', label: 'name', value: 'name',
    })
  })
})

describe('offersOf', () => {
  it('lists the ready panels of every source, then the reads with nothing picked, which only link to their source', () => {
    const template = { id: 'read-week', title: 'garmin week', panel: { id: '', title: 'garmin week', pieces: [] } }
    const offers = offersOf([garmin({ templates: [template] }), garmin({ name: 'off', enabled: false })])
    expect(offers).toEqual([
      { kind: 'ready', key: 'garmin/read-week', source: 'garmin', template },
      { kind: 'unpicked', key: 'garmin/today', source: 'garmin', read: 'today' },
    ])
  })
})

describe('originsOf', () => {
  it('says once each source read or tool a panel reads', () => {
    const p: PanelDef = { id: 'p', title: 'P', pieces: [
      { kind: 'number', title: 'a', tool: 'source__garmin', args: { read: 'today' } },
      { kind: 'number', title: 'b', tool: 'source__garmin', args: { read: 'today' } },
      { kind: 'number', title: 'c', tool: 'weather' },
    ] }
    expect(originsOf(p)).toEqual([{ tool: 'source__garmin', label: 'garmin · today' }, { tool: 'weather', label: 'weather' }])
  })
})

describe('panelHealth', () => {
  const view = (pieces: PanelView['pieces']): PanelView => ({ id: 'p', title: 'P', every: 60, fetched_at: '', pieces })
  it('reads ok, kept, failing and loading', () => {
    expect(panelHealth(null)).toBe('loading')
    expect(panelHealth(view([{ kind: 'number', title: 'a', number: 1 }]))).toBe('ok')
    expect(panelHealth(view([{ kind: 'number', title: 'a', number: 1, kept: 'no answer' }]))).toBe('kept')
    expect(panelHealth(view([{ kind: 'number', title: 'a', number: 1 }, { kind: 'number', title: 'b', problem: 'nothing at x' }]))).toBe('failing')
  })
})
