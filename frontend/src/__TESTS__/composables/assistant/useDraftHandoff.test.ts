import { describe, expect, it } from 'vitest'
import { handOffDraft, takeDraft } from '../../../composables/assistant/useDraftHandoff'
import type { DraftReadyPayload } from '../../../types/setup'

const draft: DraftReadyPayload = { name: 'n', task: 't', trigger: { type: 'manual', value: '' }, tools: ['capabilities'], workspace_id: 'ws' }

describe('useDraftHandoff', () => {
  it('hands a draft to the form once', () => {
    const key = handOffDraft(draft)
    expect(takeDraft(key)).toEqual(draft)
    expect(takeDraft(key)).toBeUndefined()
  })

  it('keeps only the draft\'s own fields, not the card around it', () => {
    const key = handOffDraft({ ...draft, key: 'k', conversationId: 'c', saved: false } as DraftReadyPayload)
    expect(takeDraft(key)).toEqual(draft)
  })

  it('gives each hand-off its own key, and nothing for an unknown or missing one', () => {
    expect(handOffDraft(draft)).not.toBe(handOffDraft(draft))
    expect(takeDraft('draft-unknown')).toBeUndefined()
    expect(takeDraft(undefined)).toBeUndefined()
  })
})
