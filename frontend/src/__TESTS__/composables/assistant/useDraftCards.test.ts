import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { useDraftCards } from '../../../composables/assistant/useDraftCards'
import { nextTick } from 'vue'
import { memoryStorage } from '../../helpers/memoryStorage'
import type { DraftReadyPayload } from '../../../types/setup'

const payload = (name = 'nightly'): DraftReadyPayload => ({ name, task: 't', trigger: { type: 'cron', value: '0 2 * * *' }, tools: ['network_scan'], workspace_id: 'ws' })

describe('useDraftCards', () => {
  it('shows only the drafts of the conversation on screen', () => {
    const current = ref<string | null>('a')
    const { offer, visible } = useDraftCards(current)
    offer('a', payload())
    offer('b', payload())
    expect(visible.value.map((c) => c.conversationId)).toEqual(['a'])
  })

  it('a redraft with the same name replaces the draft on offer, so Save never writes the old one', () => {
    const { offer, cards } = useDraftCards(ref('a'))
    offer('a', payload())
    offer('a', { ...payload(), trigger: { type: 'cron', value: '0 3 * * *' } })
    expect(cards.value).toHaveLength(1)
    expect(cards.value[0]!.trigger.value).toBe('0 3 * * *')
  })

  it('a saved card is frozen, and a changed draft shows again after Not now', () => {
    const { offer, dismiss, markSaved, cards } = useDraftCards(ref('a'))
    offer('a', payload())
    markSaved(cards.value[0]!.key)
    offer('a', { ...payload(), trigger: { type: 'cron', value: '0 3 * * *' } })
    expect(cards.value[0]!.trigger.value).toBe('0 2 * * *')
    dismiss(cards.value[0]!.key)
    offer('a', { ...payload(), trigger: { type: 'cron', value: '0 4 * * *' } })
    expect(cards.value).toHaveLength(1)
    expect(cards.value[0]!.trigger.value).toBe('0 4 * * *')
  })

  it('is one card for one name however often the event is replayed, and Not now hides it for the session', () => {
    const { offer, dismiss, cards } = useDraftCards(ref('a'))
    offer('a', payload())
    offer('a', payload())
    expect(cards.value).toHaveLength(1)
    dismiss(cards.value[0]!.key)
    offer('a', payload())
    expect(cards.value).toHaveLength(0)
  })

  // After a reload a saved draft must read saved, not offer Save again (a second Save would fail on the taken name).
  it('keeps a saved card saved, and a dismissed draft gone, across a reload', async () => {
    const storage = memoryStorage()
    const before = useDraftCards(ref('a'), storage)
    before.offer('a', payload('saved-one'))
    before.offer('a', payload('dismissed-one'))
    before.markSaved(before.cards.value[0]!.key)
    before.dismiss(before.cards.value[1]!.key)
    await nextTick()
    const after = useDraftCards(ref('a'), storage)
    expect(after.visible.value.map((c) => [c.name, c.saved])).toEqual([['saved-one', true]])
    after.offer('a', payload('dismissed-one'))
    expect(after.visible.value).toHaveLength(1)
  })
})
