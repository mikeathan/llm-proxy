import { describe, expect, it } from 'vitest'
import { withHeld, withRead } from '../../../utils/newsroom/feedHold'
import { healthOf } from '../../../utils/newsroom/sourceHealth'
import type { NewsroomDay, NewsroomEntry } from '../../../types/newsroom'

const entry = (id: number, read = false): NewsroomEntry => ({ id, watch_id: 1, at: '2026-11-20T10:00:00Z', source: 's', title: `T${id}`, link: '', read })
const day = (name: string, ...ids: number[]): NewsroomDay => ({ day: name, label: name, updates: ids.length, unread: ids.length, watches: [{ watch_id: 1, watch: 'Go', updates: ids.length, unread: ids.length, last_at: '', current: entry(ids[0]!), earlier: ids.slice(1).map((i) => entry(i)) }] })

describe('withRead', () => {
  it('marks only the ids given and counts again', () => {
    const [d] = withRead([day('2026-11-20', 1, 2)], new Set([2]), true)
    expect(d!.unread).toBe(1)
    expect(d!.watches[0]!.earlier![0]!.read).toBe(true)
    expect(d!.watches[0]!.current.read).toBe(false)
  })
})

describe('withHeld', () => {
  const before = [day('2026-11-20', 1, 2), day('2026-11-19', 3)]
  const ids = (days: NewsroomDay[]) => days.map((d) => [d.day, d.watches.flatMap((w) => [w.current, ...(w.earlier ?? [])].map((e) => e.id))])

  it('puts a held entry back in its day, or brings the day back, newest day first', () => {
    expect(ids(withHeld([day('2026-11-20', 1)], before, new Set([2, 3])))).toEqual([['2026-11-20', [1, 2]], ['2026-11-19', [3]]])
  })

  it('adds nothing twice, and nothing that is not held', () => {
    expect(ids(withHeld([day('2026-11-20', 1, 2)], before, new Set([2])))).toEqual([['2026-11-20', [1, 2]]])
    expect(withHeld([], before, new Set())).toEqual([])
  })
})

describe('healthOf', () => {
  const now = Date.parse('2026-12-24T12:00:00Z')
  it('puts a source that fails first, then a quiet one, and says nothing before anything is recorded', () => {
    expect(healthOf([], now)).toBeNull()
    const got = healthOf([
      { name: 'Fine', items: 9, newest: '2026-12-24T10:00:00Z' }, { name: 'Asleep', items: 9, newest: '2026-11-01T10:00:00Z' }, { name: 'Broken', items: 0, problem: 'could not be read', failing_since: '2026-12-20T10:00:00Z' },
    ] as never, now)!
    expect(got.lines.map((l) => [l.name, l.state])).toEqual([['Broken', 'failing'], ['Asleep', 'quiet'], ['Fine', 'ok']])
    expect(healthOf([{ name: 'Warnings', items: 0 }] as never, now)!.words).toBe('1 source · all answering') // no warning in force
    expect(got.bad).toBe(true)
    expect(got.words).toBe('3 sources · 1 not answering · 1 quiet')
  })
})
