import { describe, expect, it } from 'vitest'
import { peekDraft, stageDraft, stagedDrafts, stashDraft, takeStaged } from '../../../composables/assistant/useComposerDraft'

describe('composer draft', () => {
  it('keeps a draft per workspace until it is emptied', () => {
    stashDraft('a', 'first')
    stashDraft('b', 'second')
    expect(peekDraft('a')).toBe('first')
    expect(peekDraft('b')).toBe('second')
    expect(peekDraft('a')).toBe('first')
    stashDraft('a', '   \n')
    expect(peekDraft('a')).toBe('')
    expect(peekDraft('b')).toBe('second')
    stashDraft('b', '')
  })
  it('knows nothing about a workspace it has not seen', () => {
    expect(peekDraft('never')).toBe('')
  })
  it('stages a message for one workspace, which takes it once with its tool', () => {
    stageDraft('s', 'Build a script: x', 'propose_script_source')
    expect(stagedDrafts.value['s']).toEqual({ text: 'Build a script: x', tool: 'propose_script_source' })
    expect(takeStaged('other')).toBeNull()
    expect(takeStaged('s')).toEqual({ text: 'Build a script: x', tool: 'propose_script_source' })
    expect(takeStaged('s'), 'taken once').toBeNull()
    expect(stagedDrafts.value['s']).toBeUndefined()
  })
  it('stages a message with no tool, and a second staging replaces the first', () => {
    stageDraft('t', 'plain')
    expect(takeStaged('t')).toEqual({ text: 'plain' })
    stageDraft('t', 'one')
    stageDraft('t', 'two')
    expect(takeStaged('t')).toEqual({ text: 'two' })
  })
})
