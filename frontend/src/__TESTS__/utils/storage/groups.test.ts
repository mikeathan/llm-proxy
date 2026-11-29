import { describe, expect, it } from 'vitest'
import { groupStorage } from '../../../utils/storage/groups'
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
