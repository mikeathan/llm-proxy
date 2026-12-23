import { describe, expect, it } from 'vitest'
import { draftSentence, lineUnit, watchId, watchOf, watchPhrase, watchTarget } from '../../domain/watches'
import { bodyOf, formOf } from '../../domain/sources'
import type { HttpSource } from '../../types/panels'

describe('watch helpers', () => {
  it('makes a name the stack accepts from a label, and keeps it unique', () => {
    expect(watchId('Disk used %', [])).toBe('disk-used')
    expect(watchId('Disk used %', ['disk-used'])).toBe('disk-used-2')
    expect(watchId('123 !!!', [])).toBe('watch')
    expect(watchId('A'.repeat(60), []).length).toBeLessThanOrEqual(24)
    expect(watchId('aaaaaaaaaaaaaaaaaaaaa b', [])).toBe('aaaaaaaaaaaaaaaaaaaaa')
  })
  it('sends the line only for above and below', () => {
    const f = { id: 'x', label: ' X ', source: 's', read: 'r', field: 'f', op: 'changes' as const, value: 5, every: 300 }
    expect(watchOf(f)).not.toHaveProperty('value')
    expect(watchOf({ ...f, op: 'above' }).value).toBe(5)
    expect(watchOf(f).label).toBe('X')
    expect(watchOf({ ...f, op: 'moves' }).value).toBe(5)
  })
  it('says a watch in a phrase', () => {
    expect(watchPhrase({ op: 'above', value: 80 })).toBe('goes above 80')
    expect(watchPhrase({ op: 'changes' })).toBe('changes')
    expect(watchPhrase({ op: 'moves', value: 5 })).toBe('moves by more than 5%')
    expect(watchPhrase({ op: 'moves', value: 5 }, 'size')).toBe('moves by more than 5%')
    expect(watchPhrase({ op: 'above', value: 5e9 }, 'size')).toBe('goes above 5 GB')
    expect(watchPhrase({ op: 'below', value: 5340 }, 'duration')).toBe('goes below 1h 29m')
  })
  it('says a proposed watch in one plain sentence, with the unit of this computer\'s numbers', () => {
    const w = { id: 'd', label: 'System disk', source: '@core', read: 'machine', field: 'disks.system.used_percent', op: 'above' as const, value: 80, every: 900, enabled: true }
    expect(draftSentence(w)).toBe('Tell me when System disk goes above 80%, checked every 15 minutes.')
    expect(draftSentence({ ...w, field: 'disks.system.free_gb', op: 'below', value: 20 })).toBe('Tell me when System disk goes below 20 GB, checked every 15 minutes.')
    expect(draftSentence({ ...w, op: 'moves', value: 5, every: 300 })).toBe('Tell me when System disk moves by more than 5%, checked every 5 minutes.')
    expect(draftSentence({ ...w, source: 'nas', read: 'r', field: 'f', op: 'above', value: 5e9, every: 3600 }, 'size')).toBe('Tell me when System disk goes above 5 GB, checked every hour.')
    expect(draftSentence({ ...w, op: 'changes', value: undefined })).toBe('Tell me when System disk changes, checked every 15 minutes.')
  })
  it("draws the line in the field's own unit, and none for a time or size", () => {
    expect(lineUnit({ unit: 'W' })).toBe('W')
    expect(lineUnit({ unit: 'GB' })).toBe('')
    expect(lineUnit(undefined)).toBe('')
  })
})

describe('a read that follows another', () => {
  const src = { name: 's', url: 'https://x.example', host: 'x.example', enabled: true, auth_kind: 'none', has_secret: false, tool: 'source__s',
    reads: [{ name: 'list', path: '/l', fields: [{ label: 'Id', path: 'id' }] }, { name: 'one', from: 'list', path: '/i/{id}' }] } as HttpSource
  it('keeps from through the form and back to the body', () => {
    const body = bodyOf(formOf(src))
    expect(body.reads?.[1]?.from).toBe('list')
    expect(body.reads?.[0]).not.toHaveProperty('from')
  })
})

describe('what a card can watch', () => {
  const src = { name: 'pihole', url: 'http://p', host: 'p', enabled: true, auth_kind: 'none', has_secret: false, tool: 'source__pihole',
    reads: [{ name: 'summary', path: '/s', fields: [{ label: 'Blocked today', path: 'ads_blocked_today' }] }] } as HttpSource
  const piece = { kind: 'number' as const, title: 'Blocked', tool: 'source__pihole', args: { read: 'summary' }, path: 'ads_blocked_today' }

  it('is a number that a source read picks, named by its path and not its label', () => {
    expect(watchTarget(piece, [src])).toEqual({ source: 'pihole', read: 'summary', field: 'ads_blocked_today', label: 'Blocked today', unit: undefined })
  })
  it('marks a time or a size, which the line is typed in a unit for', () => {
    const timed = { ...src, reads: [{ name: 'summary', path: '/s', fields: [{ label: 'Runtime', path: 'ads_blocked_today', unit: 'ticks' }] }] } as HttpSource
    expect(watchTarget(piece, [timed])?.kind).toBe('duration')
    expect(watchTarget(piece, [src])?.kind).toBeUndefined()
  })
  it('is nothing for another kind, another tool, a read that does not pick the path, or a missing source', () => {
    expect(watchTarget({ ...piece, kind: 'text' }, [src])).toBeNull()
    expect(watchTarget({ ...piece, tool: 'mcp__nh__status' }, [src])).toBeNull()
    expect(watchTarget({ ...piece, path: 'other' }, [src])).toBeNull()
    expect(watchTarget({ ...piece, total: 'sum', value: 'x' }, [src])).toBeNull()
    expect(watchTarget({ ...piece, args: { read: 'nope' } }, [src])).toBeNull()
    expect(watchTarget(piece, [])).toBeNull()
    expect(watchTarget(undefined, [src])).toBeNull()
  })

  it('lets a number of this computer be watched, with no source saved', () => {
    const piece = { kind: 'number' as const, title: 'System disk', tool: 'machine', path: 'disks.system.used_percent', unit: '%' }
    expect(watchTarget(piece, [])).toEqual({ source: '@core', read: 'machine', field: 'disks.system.used_percent', label: 'System disk', unit: '%' })
    expect(watchTarget({ ...piece, path: 'cpu_percent' }, [])?.field).toBe('cpu_percent')
    expect(watchTarget({ ...piece, path: 'disks.system.path' }, [])).toBeNull()
    expect(watchTarget({ ...piece, kind: 'text' }, [])).toBeNull()
    expect(watchTarget({ ...piece, tool: 'weather' }, [])).toBeNull()
  })
})
