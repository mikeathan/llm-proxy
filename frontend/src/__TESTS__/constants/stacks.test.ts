import { describe, expect, it } from 'vitest'
import { STACK_IS_OFF_LINE, STACK_OFF_MESSAGE } from '../../constants/stacks'

// With no "Add a stack" menu entry, the words that hide a stack must say where it comes back.
describe('switching a stack off', () => {
  it('names Settings → Stacks as the way back, in the question and on the off page', () => {
    expect(STACK_OFF_MESSAGE).toContain('Settings → Stacks')
    expect(STACK_IS_OFF_LINE).toContain('Settings → Stacks')
  })
})
