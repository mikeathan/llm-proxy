import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { useSetupCards } from '../../../composables/assistant/useSetupCards'
import type { SetupNeededPayload } from '../../../types/setup'

const payload = (target = '10.0.0.0/24'): SetupNeededPayload => ({ kind: 'scan_range', target, workspace_id: 'ws' })

describe('useSetupCards', () => {
  it('shows only the cards of the conversation on screen', () => {
    const current = ref<string | null>('a')
    const { offer, visible } = useSetupCards(current)
    offer('a', payload())
    offer('b', payload())
    expect(visible.value.map((c) => c.conversationId)).toEqual(['a'])
    current.value = 'b'
    expect(visible.value.map((c) => c.conversationId)).toEqual(['b'])
  })

  it('is one card for one block however often the event is replayed', () => {
    const { offer, cards } = useSetupCards(ref('a'))
    offer('a', payload())
    offer('a', payload())
    offer('a', payload('10.1.0.0/24'))
    expect(cards.value).toHaveLength(2)
  })

  it('"Not now" hides the card for the session, a replayed event included', () => {
    const { offer, dismiss, cards } = useSetupCards(ref('a'))
    offer('a', payload())
    dismiss(cards.value[0]!.key)
    expect(cards.value).toHaveLength(0)
    offer('a', payload())
    expect(cards.value).toHaveLength(0)
  })
})
