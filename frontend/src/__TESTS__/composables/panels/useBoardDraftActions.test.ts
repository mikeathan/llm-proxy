import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { useBoardDraftActions } from '../../../composables/panels/useBoardDraftActions'
import type { BoardDraft } from '../../../types/panels'

const panels = vi.hoisted(() => ({ add: vi.fn(), list: vi.fn() }))
const dashboard = vi.hoisted(() => ({ layout: vi.fn(), save: vi.fn() }))
vi.mock('../../../services/agents/panelsService', () => ({ PanelsService: panels }))
vi.mock('../../../services/dashboard/dashboardService', () => ({ DashboardService: dashboard }))

const p = (id: string) => ({ id, title: id, pieces: [{ kind: 'number' as const, title: 'N', tool: 'source__x' }] })
const draft: BoardDraft = { title: 'Home network', sections: [{ title: 'Today', panels: [p('a'), p('b')] }, { panels: [p('c')] }] }

describe('useBoardDraftActions', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    panels.add.mockImplementation(async (x: { id: string }) => x)
    panels.list.mockResolvedValue({ enabled: true, panels: [], tools: [] })
    dashboard.layout.mockResolvedValue({ boards: [] })
    dashboard.save.mockResolvedValue(undefined)
  })

  it('saves each panel, then one layout with the new board laid out as drafted', async () => {
    const { add, state } = useBoardDraftActions(ref(draft))
    expect(await add()).toBe(true)
    expect(panels.add.mock.calls.map((c) => c[0].id)).toEqual(['a', 'b', 'c'])
    expect(dashboard.save).toHaveBeenCalledTimes(1)
    const saved = dashboard.save.mock.calls[0]![0].boards.find((b: { id: string }) => b.id === 'home-network')
    expect(saved.cards.map((c: { id: string; section: string; column: number }) => [c.id, c.section, c.column])).toEqual([['panel-a', 's1', 0], ['panel-b', 's1', 1], ['panel-c', 's2', 0]])
    expect(state.value).toBe('added')
  })

  it('uses the id the server gave a panel, which may differ from the draft', async () => {
    panels.add.mockImplementation(async (x: { id: string }) => ({ ...x, id: x.id === 'b' ? 'b-2' : x.id }))
    const { add } = useBoardDraftActions(ref(draft))
    await add()
    const ids = dashboard.save.mock.calls[0]![0].boards.at(-1).cards.map((c: { id: string }) => c.id)
    expect(ids).toEqual(['panel-a', 'panel-b-2', 'panel-c'])
  })

  it('says it first, and saves nothing, when the dashboard already has the most boards', async () => {
    dashboard.layout.mockResolvedValue({ boards: Array.from({ length: 20 }, (_, i) => ({ id: `b${i}`, name: `B${i}`, cards: [] })) })
    const { add, message, state } = useBoardDraftActions(ref(draft))
    expect(await add()).toBe(false)
    expect(panels.add).not.toHaveBeenCalled()
    expect(message.value).toMatch(/20 boards/)
    expect(state.value).toBe('idle')
  })

  it('names what saved when a panel fails, and a retry skips the panels already saved', async () => {
    panels.add.mockImplementationOnce(async (x: unknown) => x).mockRejectedValueOnce(new Error('too many panels'))
    const { add, message, state } = useBoardDraftActions(ref(draft))
    expect(await add()).toBe(false)
    expect(message.value).toMatch(/1 of 3 panels saved/)
    expect(message.value).toMatch(/too many panels/)
    expect(dashboard.save).not.toHaveBeenCalled()
    expect(state.value).toBe('idle')
    panels.add.mockImplementation(async (x: { id: string }) => x)
    expect(await add()).toBe(true)
    expect(panels.add.mock.calls.map((c) => c[0].id)).toEqual(['a', 'b', 'b', 'c'])
    expect(dashboard.save).toHaveBeenCalledTimes(1)
  })

  it('says the panels are saved when only the board could not be', async () => {
    dashboard.save.mockRejectedValueOnce(new Error('layout refused'))
    const { add, message, state } = useBoardDraftActions(ref(draft))
    expect(await add()).toBe(false)
    expect(message.value).toMatch(/3 panels are saved/)
    expect(state.value).toBe('idle')
    expect(await add()).toBe(true)
    expect(panels.add).toHaveBeenCalledTimes(3)
  })

  it('after a reload, takes a panel the server already holds under that id and title for saved, instead of being refused for ever', async () => {
    panels.list.mockResolvedValue({ enabled: true, panels: [p('a'), { ...p('b'), title: 'Someone else' }], tools: [] })
    panels.add.mockImplementation(async (x: { id: string }) => x)
    const { add } = useBoardDraftActions(ref(draft))
    expect(await add()).toBe(true)
    expect(panels.add.mock.calls.map((c) => c[0].id)).toEqual(['b', 'c'])
    expect(dashboard.save.mock.calls[0]![0].boards.at(-1).cards.map((c: { id: string }) => c.id)).toEqual(['panel-a', 'panel-b', 'panel-c'])
  })

  it('answers with the id of the board it added, to open it', async () => {
    const { add, boardId } = useBoardDraftActions(ref(draft))
    await add()
    expect(boardId.value).toBe('home-network')
  })
})
