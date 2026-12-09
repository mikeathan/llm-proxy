import { describe, expect, it } from 'vitest'
import { groupStorage, storageFileName } from '../../../utils/storage/groups'
import type { StorageReport, StorageRow } from '../../../types/storage'

const row = (id: string, owner: string, bytes: number, described = true): StorageRow => ({ id, title: id, owner, entries: [id], bytes, described })
const report = (rows: StorageRow[], workspaces?: StorageRow): StorageReport => ({ root: '/d', rows, total: 0, free: 0, size: 0, level: 'ok', ...(workspaces ? { workspaces } : {}) })

describe('groupStorage', () => {
  it('puts this service first, the stacks in their menu order, the workspaces next and the unrecognised last, each with its total', () => {
    const groups = groupStorage(report(
      [row('a', 'newsroom', 5), row('b', 'core', 10), row('c', 'core', 30), row('d', 'network', 7), row('x', '', 3, false), row('y', 'radio', 1)],
      row('workspaces', 'people', 100),
    ))
    expect(groups.map((g) => g.id)).toEqual(['core', 'network', 'radio', 'newsroom', 'people', 'other'])
    expect(groups[0]).toMatchObject({ label: 'This service', bytes: 40, other: false })
    expect(groups[0]?.rows.map((r) => r.id)).toEqual(['c', 'b'])
    expect(groups[groups.length - 1]).toMatchObject({ id: 'other', other: true, bytes: 3 })
  })

  it('leaves out a group with nothing in it, and names a stack it does not know by its id', () => {
    const groups = groupStorage(report([row('z', 'mystack', 1)]))
    expect(groups.map((g) => [g.id, g.label])).toEqual([['mystack', 'mystack']])
  })
})

describe('storageFileName', () => {
  const row = (r: Partial<StorageRow>): StorageRow => ({ id: 'x', title: 'x', owner: 'radio', entries: ['radio.db'], bytes: 1, described: true, ...r })
  it('gives a stack file\'s name when the stack titled it in words', () => {
    expect(storageFileName(row({ title: 'Radio devices and events heard nearby' }))).toBe('radio.db')
  })
  it('gives nothing when the title is already the file name', () => {
    expect(storageFileName(row({ title: 'radio.db' }))).toBe('')
  })
  it('gives nothing for the core\'s stores, the workspaces or an undescribed file', () => {
    expect(storageFileName(row({ owner: 'core', title: 'Logs', entries: ['logs'] }))).toBe('')
    expect(storageFileName(row({ owner: 'people', title: 'Workspaces', entries: ['/ws'] }))).toBe('')
    expect(storageFileName(row({ owner: '', title: 'Other', described: false }))).toBe('')
  })
})
