import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { PANEL_DRAFT_KIND, usePanelDrafts } from '../../../composables/assistant/usePanelDrafts'
import { memoryStorage } from '../../helpers/memoryStorage'
import type { PanelDef, ToolCardPayload } from '../../../types/panels'

const panel = (title = 'TV'): PanelDef => ({ id: 'tv', title, pieces: [{ kind: 'number', title: 'Power', tool: 'mcp__nh__query', path: 'value', unit: 'W' }] })
const card = (data: unknown, kind = PANEL_DRAFT_KIND): ToolCardPayload => ({ kind, data, workspace_id: 'ws' })

describe('usePanelDrafts', () => {
  it('shows one card per panel in the conversation on screen, and a redraft replaces it', () => {
    const { offer, visible, cards } = usePanelDrafts(ref('a'), memoryStorage())
    offer('a', card(panel()))
    offer('a', card(panel('TV power')))
    offer('b', card(panel()))
    expect(cards.value).toHaveLength(2)
    expect(visible.value.map((c) => c.panel.title)).toEqual(['TV power'])
  })

  it('draws only the kinds it knows and only data that is a panel', () => {
    const { offer, cards } = usePanelDrafts(ref('a'), memoryStorage())
    offer('a', card(panel(), 'something_else'))
    offer('a', card({ id: 'x', title: 'X', pieces: [{ kind: 'html', title: 't', tool: 'x' }] }))
    offer('a', card('<b>not a panel</b>'))
    expect(cards.value).toHaveLength(0)
  })

  it('an added card is frozen; a later change gets its own card; Not now stays said for that draft', () => {
    const { offer, cards, markAdded, dismiss } = usePanelDrafts(ref('a'), memoryStorage())
    offer('a', card(panel()))
    markAdded(cards.value[0]!.key)
    offer('a', card(panel('Changed')))
    expect(cards.value.map((c) => c.panel.title)).toEqual(['TV', 'Changed'])
    expect(cards.value[1]!.added).toBeUndefined()
    offer('a', card(panel('Changed')))
    offer('a', card(panel()))
    expect(cards.value).toHaveLength(2)
    dismiss(cards.value[1]!.key)
    offer('a', card(panel('Changed')))
    expect(cards.value).toHaveLength(1)
    offer('a', card(panel('Other')))
    expect(cards.value).toHaveLength(2)
  })

  it('keeps the saved panel a draft replaces, and saves the panel without it', () => {
    const { offer, cards } = usePanelDrafts(ref('a'), memoryStorage())
    offer('a', { kind: PANEL_DRAFT_KIND, workspace_id: 'ws', data: { ...panel('TV now'), replaces: 'tv', replaces_title: 'TV' } })
    expect(cards.value[0]!.replaces).toEqual({ id: 'tv', title: 'TV' })
    expect(cards.value[0]!.panel).not.toHaveProperty('replaces')
  })

  it('keeps the note beside the panel, never in it, and a redraft without one clears it', async () => {
    const storage = memoryStorage()
    const { offer, cards } = usePanelDrafts(ref('a'), storage)
    offer('a', card({ ...panel(), note: 'Made from the answer.' }))
    expect(cards.value[0]!.note).toBe('Made from the answer.')
    expect(cards.value[0]!.panel).not.toHaveProperty('note')
    await nextTick()
    expect(usePanelDrafts(ref('a'), storage).cards.value[0]!.note).toBe('Made from the answer.')
    offer('a', card(panel('TV power')))
    expect(cards.value).toHaveLength(1)
    expect(cards.value[0]!.note).toBeUndefined()
    offer('a', card({ ...panel('Third'), note: { a: 1 } }))
    expect(cards.value[0]!.note).toBeUndefined()
    expect(cards.value[0]!.panel).not.toHaveProperty('note')
  })
})
