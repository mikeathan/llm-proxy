import { describe, expect, it } from 'vitest'
import { dropTarget, isSamePlace } from '../../domain/dropTarget'
import type { DropColumnRect } from '../../types/dashboard'

// Two sections: Outside (two columns, 0-400 and 420-820, y 0-300) and Day (one column, y 320-500).
const columns: DropColumnRect[] = [
  { section: 'out', column: 0, left: 0, right: 400, top: 0, bottom: 300, cards: [{ id: 'a', top: 0, bottom: 100 }, { id: 'b', top: 116, bottom: 216 }] },
  { section: 'out', column: 1, left: 420, right: 820, top: 0, bottom: 300, cards: [{ id: 'c', top: 0, bottom: 150 }] },
  { section: 'day', column: 0, left: 0, right: 820, top: 320, bottom: 500, cards: [] },
]

describe('dropTarget', () => {
  it('goes before the first card whose middle is below the pointer', () => {
    expect(dropTarget(columns, 100, 20)).toEqual({ section: 'out', column: 0, before: 'a' })
    expect(dropTarget(columns, 100, 120)).toEqual({ section: 'out', column: 0, before: 'b' })
  })
  it('goes after a card when the pointer is below its middle, and to the end below the last one', () => {
    expect(dropTarget(columns, 100, 60)).toEqual({ section: 'out', column: 0, before: 'b' })
    expect(dropTarget(columns, 100, 280)).toEqual({ section: 'out', column: 0, before: null })
  })
  it('picks the column the pointer is in, an empty one too', () => {
    expect(dropTarget(columns, 600, 200)).toEqual({ section: 'out', column: 1, before: null })
    expect(dropTarget(columns, 300, 400)).toEqual({ section: 'day', column: 0, before: null })
  })
  it('takes the nearest column for a point in a gap or outside', () => {
    expect(dropTarget(columns, 410, 50)).toEqual({ section: 'out', column: 0, before: 'b' }) // the gap between the two columns, nearer the first
    expect(dropTarget(columns, 415, 50)).toEqual({ section: 'out', column: 1, before: 'c' }) // nearer the second
    expect(dropTarget(columns, 100, 312)).toEqual({ section: 'day', column: 0, before: null }) // the gap between the sections
    expect(dropTarget(columns, -50, -50)).toEqual({ section: 'out', column: 0, before: 'a' })
  })
  it('has no target when there are no columns', () => {
    expect(dropTarget([], 1, 1)).toBeNull()
  })
})

describe('isSamePlace', () => {
  it('is true only for the column and the card the dragged one already stands before', () => {
    expect(isSamePlace({ section: 'out', column: 0, before: 'b' }, { section: 'out', column: 0, next: 'b' })).toBe(true)
    expect(isSamePlace({ section: 'out', column: 0, before: null }, { section: 'out', column: 0, next: 'b' })).toBe(false)
    expect(isSamePlace({ section: 'out', column: 1, before: 'b' }, { section: 'out', column: 0, next: 'b' })).toBe(false)
  })
})
