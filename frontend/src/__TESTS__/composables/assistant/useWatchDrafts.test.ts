import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { WATCH_DRAFT_KIND, useWatchDrafts } from '../../../composables/assistant/useWatchDrafts'
import { memoryStorage } from '../../helpers/memoryStorage'
import type { ToolCardPayload } from '../../../types/panels'

const watch = (over: Record<string, unknown> = {}) => ({ id: 'system-disk', label: 'System disk', source: '@core', read: 'machine', field: 'disks.system.used_percent', op: 'above', value: 80, every: 900, enabled: true, ...over })
const data = (over: Record<string, unknown> = {}, now = '84') => ({ watch: watch(over), now, channels: ['telegram'] })
const card = (d: unknown, kind = WATCH_DRAFT_KIND): ToolCardPayload => ({ kind, data: d, workspace_id: 'ws' })

describe('useWatchDrafts', () => {
  it('shows one card per watch in the conversation on screen, and a redraft replaces the open one', () => {
    const { offer, visible, cards } = useWatchDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    offer('a', card(data({ value: 90 })))
    offer('b', card(data()))
    expect(cards.value).toHaveLength(2)
    expect(visible.value.map((c) => c.watch.value)).toEqual([90])
  })

  it('ignores a replayed event', () => {
    const { offer, cards } = useWatchDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    offer('a', card(data()))
    expect(cards.value).toHaveLength(1)
  })

  it('draws only the kind it knows and only data of the checked shape', () => {
    const { offer, cards } = useWatchDrafts(ref('a'), memoryStorage())
    offer('a', card(data(), 'panel_draft'))
    for (const bad of [
      '<b>not a watch</b>', null, { watch: watch({ op: 'near' }), now: '1', channels: [] }, { watch: watch({ every: 'soon' }), now: '1', channels: [] },
      { watch: watch({ label: 5 }), now: '1', channels: [] }, { watch: watch(), now: 5, channels: [] }, { watch: watch(), now: '1', channels: [7] }, { now: '1', channels: [] },
    ]) offer('a', card(bad))
    expect(cards.value).toHaveLength(0)
  })

  it('a started card is frozen; Not now stays said for that draft', () => {
    const { offer, cards, markStarted, dismiss } = useWatchDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    markStarted(cards.value[0]!.key)
    offer('a', card(data({ value: 95 })))
    expect(cards.value).toHaveLength(2)
    expect(cards.value[0]!.started).toBe(true)
    dismiss(cards.value[1]!.key)
    offer('a', card(data({ value: 95 })))
    expect(cards.value).toHaveLength(1)
  })

  it('keeps the cards across a reload', async () => {
    const storage = memoryStorage()
    useWatchDrafts(ref('a'), storage).offer('a', card(data()))
    await nextTick()
    expect(useWatchDrafts(ref('a'), storage).visible.value).toHaveLength(1)
  })
})
