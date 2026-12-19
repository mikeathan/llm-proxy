import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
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

  // The shape the Agents stack's POST /admin/api/scripts/panel answers: omitempty leaves out path, args and the like.
  const fromScript = () => ({ id: 'top-played', title: 'Top played', every: 60, pieces: [{ kind: 'table', title: 'Top played', tool: 'script_top_played', columns: [{ label: 'Title', path: 'title' }, { label: 'Play count', path: 'play_count' }] }] })

  it('a panel the owner asked for is shown, even after an earlier "Not now" for the same draft', () => {
    const { request, offer, cards, dismiss, visible } = usePanelDrafts(ref('a'), memoryStorage())
    expect(request('a', card(fromScript()))).toBe('shown')
    expect(visible.value.map((c) => c.panel.id)).toEqual(['top-played'])
    expect(request('a', card(fromScript())), 'asking twice stays one card').toBe('shown')
    expect(cards.value).toHaveLength(1)
    dismiss(cards.value[0]!.key)
    offer('a', card(fromScript()))
    expect(cards.value, 'a proposal a tool repeats stays hidden').toHaveLength(0)
    expect(request('a', card(fromScript())), 'a press is not').toBe('shown')
    expect(cards.value).toHaveLength(1)
  })

  it('says so when that panel is already added, or when the data is not a panel', () => {
    const { request, cards, markAdded } = usePanelDrafts(ref('a'), memoryStorage())
    request('a', card(fromScript()))
    markAdded(cards.value[0]!.key)
    expect(request('a', card(fromScript()))).toBe('added')
    expect(cards.value).toHaveLength(1)
    expect(request('a', card({ id: 'x', title: 'X', pieces: [{ kind: 'html', title: 't', tool: 'x' }] }))).toBe('invalid')
    expect(request('a', card('<b>x</b>'))).toBe('invalid')
  })
})
