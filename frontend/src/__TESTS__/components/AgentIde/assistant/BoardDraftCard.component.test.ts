import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import BoardDraftCard from '../../../../components/AgentIde/assistant/BoardDraftCard.vue'
import { toDashboard } from '../../../../router/routes'
import type { BoardDraftCard as Card } from '../../../../types/panels'

const panels = vi.hoisted(() => ({ add: vi.fn(), list: vi.fn() }))
const dashboard = vi.hoisted(() => ({ layout: vi.fn(), save: vi.fn() }))
vi.mock('../../../../services/agents/panelsService', () => ({ PanelsService: panels }))
vi.mock('../../../../services/dashboard/dashboardService', () => ({ DashboardService: dashboard }))
const push = vi.hoisted(() => vi.fn())
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))

const p = (id: string, title = id.toUpperCase()) => ({ id, title, pieces: [{ kind: 'number' as const, title: 'N', tool: 'source__x' }] })
const card = (over: Partial<Card> = {}): Card => ({
  key: 'a|ws|Home network', conversationId: 'a', workspace_id: 'ws',
  board: { title: 'Home network', sections: [{ title: 'Today', panels: [p('a'), p('b')] }, { panels: [p('c', '<b>C</b>')] }] },
  ...over,
})
const mountCard = async (c: Card = card()) => {
  const w = mount(BoardDraftCard, { props: { card: c }, global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}

describe('BoardDraftCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    panels.add.mockImplementation(async (x: unknown) => x)
    panels.list.mockResolvedValue({ enabled: true, panels: [], tools: [] })
    dashboard.layout.mockResolvedValue({ boards: [] })
    dashboard.save.mockResolvedValue(undefined)
  })

  it('outlines the sections and their panels as text, says nothing is saved, and offers one primary action', async () => {
    const w = await mountCard()
    expect(w.get('[data-test="board-draft-title"]').text()).toBe('Home network')
    const rows = w.findAll('[data-test="board-draft-section"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.text()).toContain('Today')
    expect(rows[0]!.findAll('[data-test="board-draft-panel"]').map((x) => x.text())).toEqual(['A', 'B'])
    expect(rows[1]!.get('[data-test="board-draft-panel"]').text()).toBe('<b>C</b>')
    expect(rows[1]!.find('b').exists()).toBe(false)
    expect(w.text()).toContain('3 panels and a board')
    expect(w.text()).toContain('Nothing is saved until you add it')
    expect(w.findAll('[data-test="board-draft-add"]')).toHaveLength(1)
    expect(w.get('[data-test="board-draft-add"]').text()).toBe('Add board')
  })

  it('shows the note as text until the board is added', async () => {
    const w = await mountCard(card({ note: 'A: made from <b>the answer</b>.' }))
    expect(w.get('[data-test="board-draft-note"]').text()).toBe('A: made from <b>the answer</b>.')
    expect(w.find('[data-test="board-draft-note"] b').exists()).toBe(false)
    await w.get('[data-test="board-draft-add"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test="board-draft-note"]').exists()).toBe(false)
    expect((await mountCard()).find('[data-test="board-draft-note"]').exists()).toBe(false)
  })

  it('adds the board, then offers to open it and tells the chat', async () => {
    const w = await mountCard()
    await w.get('[data-test="board-draft-add"]').trigger('click')
    await flushPromises()
    expect(panels.add).toHaveBeenCalledTimes(3)
    expect(dashboard.save).toHaveBeenCalledTimes(1)
    expect(w.emitted('added')).toHaveLength(1)
    expect(w.find('[data-test="board-draft-add"]').exists()).toBe(false)
    await w.get('[data-test="board-draft-open"]').trigger('click')
    expect(w.get('[data-test="board-draft-open"]').text()).toBe('Open the board')
    expect(push).toHaveBeenCalledWith(toDashboard('home-network'))
  })

  it('shows what saved when a panel fails, in place, and keeps Add board for a retry', async () => {
    panels.add.mockImplementationOnce(async (x: unknown) => x).mockRejectedValueOnce(new Error('refused'))
    const w = await mountCard()
    await w.get('[data-test="board-draft-add"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="board-draft-error"]').text()).toContain('1 of 3 panels saved')
    expect(w.get('[data-test="board-draft-add"]').attributes('disabled')).toBeUndefined()
    expect(w.emitted('added')).toBeUndefined()
  })

  it('shows an added card as added, without Add, and Not now asks to drop an open one', async () => {
    const added = await mountCard(card({ added: true }))
    expect(added.find('[data-test="board-draft-add"]').exists()).toBe(false)
    expect(added.text()).toContain('Added')
    const open = await mountCard()
    await open.get('[data-test="board-draft-dismiss"]').trigger('click')
    expect(open.emitted('dismiss')).toHaveLength(1)
  })
})
