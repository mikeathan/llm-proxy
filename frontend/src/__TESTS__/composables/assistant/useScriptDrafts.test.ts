import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { SCRIPT_DRAFT_KIND, useScriptDrafts } from '../../../composables/assistant/useScriptDrafts'
import { memoryStorage } from '../../helpers/memoryStorage'
import type { ToolCardPayload } from '../../../types/panels'

const data = (over: Record<string, unknown> = {}) => ({ build: 'b1', request: 'sum the values', source: 'router', read: 'summary', ...over })
const card = (d: unknown, kind = SCRIPT_DRAFT_KIND): ToolCardPayload => ({ kind, data: d, workspace_id: 'ws' })

describe('useScriptDrafts', () => {
  it('shows one card per build in the conversation on screen, and a replayed event adds nothing', () => {
    const { offer, visible, cards } = useScriptDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    offer('a', card(data()))
    offer('a', card(data({ build: 'b2' })))
    offer('b', card(data({ build: 'b3' })))
    expect(cards.value).toHaveLength(3)
    expect(visible.value.map((c) => c.build)).toEqual(['b1', 'b2'])
  })

  it('draws only the kind it knows and only data of the checked shape', () => {
    const { offer, cards } = useScriptDrafts(ref('a'), memoryStorage())
    offer('a', card(data(), 'watch_draft'))
    for (const bad of ['<b>x</b>', null, data({ build: '' }), data({ build: 5 }), data({ request: 1 }), { request: 'x', source: 's', read: 'r' }]) offer('a', card(bad))
    expect(cards.value).toHaveLength(0)
  })

  it('Not now stays said for that build; an added card is marked', () => {
    const { offer, cards, markAdded, dismiss } = useScriptDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    markAdded('a|ws|b1')
    expect(cards.value[0].added).toBe(true)
    dismiss('a|ws|b1')
    offer('a', card(data()))
    expect(cards.value).toHaveLength(0)
  })

  it('marks a replaced card as added, replaced and under the id it kept', () => {
    const { offer, cards, markReplaced } = useScriptDrafts(ref('a'), memoryStorage())
    offer('a', card(data()))
    markReplaced('a|ws|b1', 'sum_of_values')
    expect(cards.value[0]).toMatchObject({ added: true, replaced: true, scriptId: 'sum_of_values' })
  })

  it('keeps the cards across a reload', async () => {
    const storage = memoryStorage()
    useScriptDrafts(ref('a'), storage).offer('a', card(data()))
    await nextTick()
    expect(useScriptDrafts(ref('a'), storage).visible.value).toHaveLength(1)
  })
  // Adding the script approves its calls, so a card that could not show one of them is not shown (ADR-0156).
  it('keeps the calls of a build over calls, and shows no card with a call it cannot read', () => {
    const { offer, cards } = useScriptDrafts(ref('a'), memoryStorage())
    const call = { name: 'a', server: 's', tool: 't', fields: [{ label: 'L', path: 'p' }] }
    const bare = { name: 'films', server: '', tool: 'source__jellyfin', args: { read: 'films' } }
    offer('a', card(data({ build: 'b8', source_kind: 'mcp-calls', read: '', calls: [call, { name: 5 }] })))
    offer('a', card(data({ build: 'b7', source_kind: 'mcp-calls', read: '' })))
    expect(cards.value).toHaveLength(0)
    offer('a', card(data({ build: 'b9', source_kind: 'mcp-calls', read: '', calls: [call, bare] })))
    expect(cards.value[0].source_kind).toBe('mcp-calls')
    expect(cards.value[0].calls).toEqual([call, bare])
  })
})
