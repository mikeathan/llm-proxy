import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { MCP_READ_DRAFT_KIND, useMcpReadDrafts } from '../../../composables/assistant/useMcpReadDrafts'
import { memoryStorage } from '../../helpers/memoryStorage'
import type { ToolCardPayload } from '../../../types/panels'

const read = (over: Record<string, unknown> = {}) => ({ name: 'garden', tool: 'query_device', args: { target_name: 'Garden temperature' }, about: 'The garden', ...over })
const data = (over: Record<string, unknown> = {}) => ({ server: 'nodeherder', read: read(over) })
const card = (d: unknown, kind = MCP_READ_DRAFT_KIND): ToolCardPayload => ({ kind, data: d, workspace_id: 'ws' })

describe('useMcpReadDrafts', () => {
  it('shows one card per read in the conversation on screen, and a redraft replaces the open one', () => {
    const { offer, visible, cards } = useMcpReadDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    offer('a', card(data({ args: { target_name: 'Attic air sensor' } })))
    offer('b', card(data()))
    expect(cards.value).toHaveLength(2)
    expect(visible.value.map((c) => c.read.args)).toEqual([{ target_name: 'Attic air sensor' }])
  })

  it('ignores a replayed event', () => {
    const { offer, cards } = useMcpReadDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    offer('a', card(data()))
    expect(cards.value).toHaveLength(1)
  })

  it('draws only the kind it knows and only data of the checked shape', () => {
    const { offer, cards } = useMcpReadDrafts(ref('a'), memoryStorage())
    offer('a', card(data(), 'script_draft'))
    for (const bad of [
      '<b>not a read</b>', null, { read: read() }, { server: '', read: read() }, { server: 'n', read: read({ name: '' }) }, { server: 'n', read: read({ tool: 5 }) },
      { server: 'n', read: read({ args: ['x'] }) }, { server: 'n', read: read({ fields: [{ label: 'x' }] }) }, { server: 'n', read: read({ about: 3 }) },
    ]) offer('a', card(bad))
    expect(cards.value).toHaveLength(0)
  })

  it('a saved card is frozen; Not now stays said for that draft', () => {
    const { offer, cards, markSaved, dismiss } = useMcpReadDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    markSaved(cards.value[0]!.key)
    offer('a', card(data({ name: 'garden', args: { target_name: 'Garden door' } })))
    expect(cards.value).toHaveLength(2)
    expect(cards.value[0]!.saved).toBe(true)
    dismiss(cards.value[1]!.key)
    offer('a', card(data({ args: { target_name: 'Garden door' } })))
    expect(cards.value).toHaveLength(1)
  })

  it('keeps the cards across a reload', async () => {
    const storage = memoryStorage()
    useMcpReadDrafts(ref('a'), storage).offer('a', card(data()))
    await nextTick()
    expect(useMcpReadDrafts(ref('a'), storage).visible.value).toHaveLength(1)
  })
})
