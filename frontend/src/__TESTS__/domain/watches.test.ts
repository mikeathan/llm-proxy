import { describe, expect, it } from 'vitest'
import { fieldsOf, watchId, watchOf } from '../../domain/watches'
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
  })
  it('lists the values a read picks', () => {
    expect(fieldsOf([{ name: 'a', path: '/a', fields: [{ label: 'L', path: 'p' }] }], 'a')).toHaveLength(1)
    expect(fieldsOf([], 'a')).toEqual([])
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
