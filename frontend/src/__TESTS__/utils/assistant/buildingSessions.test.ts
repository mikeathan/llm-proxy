import { describe, expect, it } from 'vitest'
import { isBuilding, markBuilding } from '../../../utils/assistant/buildingSessions'

describe('buildingSessions', () => {
  it('marks a conversation while its build runs and clears it when the build ends', () => {
    markBuilding('c1', true)
    expect(isBuilding('c1')).toBe(true)
    markBuilding('c1', false)
    expect(isBuilding('c1')).toBe(false)
  })

  it('lets a mark expire so an unread build cannot leave a conversation building for good', () => {
    markBuilding('c2', true, 0)
    expect(isBuilding('c2', 10 * 60 * 1000)).toBe(true)
    expect(isBuilding('c2', 12 * 60 * 1000)).toBe(false)
  })
})
