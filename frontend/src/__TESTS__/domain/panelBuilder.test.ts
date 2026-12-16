import { describe, expect, it } from 'vitest'
import { autoTitleOf, categoriesOfPanel, chipsOf, columnPiece, matchesPanel, matchesSourceRow, originLabel, originsOf, panelHealth, pieceOf, readCounts, shortTemplateTitle, sourceRowsOf } from '../../domain/panelBuilder'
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

describe('sourceRowsOf', () => {
  it('gives one row per source that is on, by category then name, with its ready panels and how many reads it has', () => {
    const template = { id: 'read-week', title: 'garmin week', panel: { id: '', title: 'garmin week', pieces: [] } }
    const rows = sourceRowsOf([
      garmin({ name: 'zulu', category: 'media' }), garmin({ templates: [template], category: 'health' }), garmin({ name: 'off', enabled: false }), garmin({ name: 'misc' }),
    ])
    expect(rows).toEqual([
      { name: 'garmin', category: 'health', reads: 2, templates: [template] },
      { name: 'zulu', category: 'media', reads: 2, templates: [] },
      { name: 'misc', category: 'other', reads: 2, templates: [] },
    ])
  })
})

const piece = (tool: string, read?: string) => ({ kind: 'number' as const, title: 'x', tool, ...(read ? { args: { read } } : {}) })

describe('categories and search', () => {
  const sources = [garmin({ category: 'health' }), garmin({ name: 'jellyfin', category: 'media' })]
  const mixed: PanelDef = { id: 'm', title: 'Morning', pieces: [piece('source__garmin', 'today'), piece('weather')] }

  it('puts a panel under the categories of the sources it reads, and a tool that is no source under Other', () => {
    expect([...categoriesOfPanel(mixed, sources)]).toEqual(['health', 'other'])
  })
  it('offers a chip for each category that has a source or a panel, in the fixed order', () => {
    expect(chipsOf(sourceRowsOf(sources), [mixed], sources)).toEqual(['health', 'media', 'other'])
  })
  it('matches a panel by category and by its title or what it reads', () => {
    expect(matchesPanel(mixed, sources, 'health', '')).toBe(true)
    expect(matchesPanel(mixed, sources, 'media', '')).toBe(false)
    expect(matchesPanel(mixed, sources, 'all', 'GARMIN · tod')).toBe(true)
    expect(matchesPanel(mixed, sources, 'all', 'morn')).toBe(true)
    expect(matchesPanel(mixed, sources, 'all', 'plex')).toBe(false)
  })
  it('matches a source row by category and by its name or a ready panel\'s title', () => {
    const row = { name: 'jellyfin', category: 'media' as const, reads: 4, templates: [{ id: 't', title: 'jellyfin movies', panel: { id: '', title: '', pieces: [] } }] }
    expect(matchesSourceRow(row, 'media', 'movies')).toBe(true)
    expect(matchesSourceRow(row, 'health', '')).toBe(false)
    expect(matchesSourceRow(row, 'all', 'garmin')).toBe(false)
  })
  it('shortens a ready panel\'s title on its source\'s row', () => {
    expect(shortTemplateTitle('jellyfin', 'jellyfin movies')).toBe('movies')
    expect(shortTemplateTitle('hollyar', 'Hollyar logs')).toBe('Hollyar logs')
  })
})

describe('several reads in one panel', () => {
  it('counts the pieces each read of a source gives', () => {
    const pieces = [piece('source__garmin', 'today'), piece('source__garmin', 'today'), piece('source__garmin', 'sleep'), piece('source__hollyar', 'today')]
    expect(readCounts(pieces, 'source__garmin')).toEqual({ today: 2, sleep: 1 })
  })
  it('titles a panel after what it reads: one read, one source, or two sources', () => {
    expect(autoTitleOf([])).toBe('')
    expect(autoTitleOf([piece('source__garmin', 'today'), piece('source__garmin', 'today')])).toBe('garmin today')
    expect(autoTitleOf([piece('source__garmin', 'today'), piece('source__garmin', 'sleep')])).toBe('garmin')
    expect(autoTitleOf([piece('source__garmin', 'today'), piece('weather')])).toBe('garmin and weather')
    expect(autoTitleOf([piece('source__a', 'x'), piece('source__b', 'x'), piece('source__c', 'x')])).toBe('a and 2 more')
  })
  it('names where a piece reads from', () => {
    expect(originLabel(piece('source__garmin', 'sleep'))).toBe('garmin · sleep')
    expect(originLabel(piece('weather'))).toBe('weather')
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
