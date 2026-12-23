import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PanelDraftCard from '../../../../components/AgentIde/assistant/PanelDraftCard.vue'
import type { PanelDraftCard as Card } from '../../../../types/panels'

const service = vi.hoisted(() => ({ add: vi.fn(), change: vi.fn(), preview: vi.fn(), list: vi.fn(), data: vi.fn(), remove: vi.fn() }))
vi.mock('../../../../services/agents/panelsService', () => ({ PanelsService: service }))
const placeOnHome = vi.hoisted(() => vi.fn())
vi.mock('../../../../composables/panels/usePanelDraftActions', async (orig) => ({ ...(await orig<object>()), placeOnHome }))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))

const card = (over: Partial<Card> = {}): Card => ({
  key: 'k', conversationId: 'c', workspace_id: 'ws', panel: { id: 'tv', title: 'TV now', pieces: [{ kind: 'number', title: 'Power', tool: 'source__tv', args: { read: 'power' } }] }, ...over,
})

describe('PanelDraftCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    service.add.mockImplementation(async (p: unknown) => p)
    service.change.mockImplementation(async (p: unknown) => p)
  })

  it('shows the note as text until the panel is added, and does not save it', async () => {
    const w = mount(PanelDraftCard, { props: { card: card({ note: 'Made from <b>the answer</b>.' }) }, global: { stubs: { Icon: true } } })
    expect(w.get('[data-test="panel-draft-note"]').text()).toBe('Made from <b>the answer</b>.')
    expect(w.find('[data-test="panel-draft-note"] b').exists()).toBe(false)
    await w.get('[data-test="panel-draft-add"]').trigger('click')
    await flushPromises()
    expect(service.add.mock.calls[0]![0]).not.toHaveProperty('note')
    expect(w.find('[data-test="panel-draft-note"]').exists()).toBe(false)
  })

  it('has no note line when the panel is as it was drafted', () => {
    const w = mount(PanelDraftCard, { props: { card: card() }, global: { stubs: { Icon: true } } })
    expect(w.find('[data-test="panel-draft-note"]').exists()).toBe(false)
  })

  it('adds a new panel to Home', async () => {
    const w = mount(PanelDraftCard, { props: { card: card() }, global: { stubs: { Icon: true } } })
    expect(w.get('[data-test="panel-draft-add"]').text()).toBe('Add to Home')
    await w.get('[data-test="panel-draft-add"]').trigger('click')
    await flushPromises()
    expect(service.add).toHaveBeenCalled()
    expect(service.change).not.toHaveBeenCalled()
  })

  it('replaces the saved panel it names, in place', async () => {
    const w = mount(PanelDraftCard, { props: { card: card({ replaces: { id: 'tv', title: 'TV' } }) }, global: { stubs: { Icon: true } } })
    expect(w.get('[data-test="panel-draft-replaces"]').text()).toContain('TV')
    expect(w.get('[data-test="panel-draft-add"]').text()).toBe('Replace')
    await w.get('[data-test="panel-draft-add"]').trigger('click')
    await flushPromises()
    expect(service.change).toHaveBeenCalledWith(expect.objectContaining({ id: 'tv' }))
    expect(service.add).not.toHaveBeenCalled()
    expect(w.text()).toContain('Replaced')
  })

  it('lists each button with the exact call it would run', () => {
    const panel = { ...card().panel, actions: [{ label: 'Restart', tool: 'mcp__nh__restart', args: { target: 'plug' } }] }
    const w = mount(PanelDraftCard, { props: { card: card({ panel }) }, global: { stubs: { Icon: true } } })
    const text = w.get('[data-test="panel-draft-actions"]').text()
    expect(text).toContain('Restart')
    expect(text).toContain('mcp__nh__restart')
    expect(text).toContain('plug')
  })

  it('shows every value a list may send, since adding the panel approves them all', () => {
    const panel = { ...card().panel, choices: [{ name: 'read', label: 'Room', options: [{ label: 'Bath', value: 'power' }, { label: 'Hall', value: ['hall', 'x'.repeat(900)] }] }] }
    const w = mount(PanelDraftCard, { props: { card: card({ panel }) }, global: { stubs: { Icon: true } } })
    const text = w.get('[data-test="choice-values"]').text()
    expect(text).toContain('sets read to one of')
    expect(text).toContain('power')
    expect(text).toContain('x'.repeat(900))
  })

  it('says which values a button asks for at the press', () => {
    const panel = { ...card().panel, actions: [{ label: 'Say', tool: 'mcp__files__echo', inputs: [{ name: 'text', label: 'What to say', kind: 'text' as const }] }] }
    const w = mount(PanelDraftCard, { props: { card: card({ panel }) }, global: { stubs: { Icon: true } } })
    expect(w.get('[data-test="panel-draft-inputs"]').text()).toBe('asks you for: What to say')
  })
})
