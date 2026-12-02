import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { usePanelDraftActions } from '../../../composables/panels/usePanelDraftActions'
import type { PanelDef } from '../../../types/panels'

const panels = vi.hoisted(() => ({ add: vi.fn(), change: vi.fn(), preview: vi.fn() }))
const dashboard = vi.hoisted(() => ({ layout: vi.fn(), save: vi.fn() }))
vi.mock('../../../services/agents/panelsService', () => ({ PanelsService: panels }))
vi.mock('../../../services/dashboard/dashboardService', () => ({ DashboardService: dashboard }))

const panel: PanelDef = { id: 'tv', title: 'TV', pieces: [{ kind: 'number', title: 'Power', tool: 'source__tv' }] }

describe('usePanelDraftActions', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    panels.add.mockImplementation(async (p: PanelDef) => p)
    panels.change.mockImplementation(async (p: PanelDef) => p)
    dashboard.layout.mockResolvedValue({ boards: [] })
    dashboard.save.mockResolvedValue(undefined)
  })

  it('adds a new panel and puts its card on Home', async () => {
    const { add, state } = usePanelDraftActions(ref(panel))
    expect(await add()).toBe(true)
    expect(panels.add).toHaveBeenCalled()
    expect(dashboard.save).toHaveBeenCalled()
    expect(state.value).toBe('added')
  })

  it('saves a replacing draft over the panel and leaves every board as it is', async () => {
    const { add, state } = usePanelDraftActions(ref(panel), ref(true))
    expect(await add()).toBe(true)
    expect(panels.change).toHaveBeenCalledWith(panel)
    expect(panels.add).not.toHaveBeenCalled()
    expect(dashboard.layout).not.toHaveBeenCalled()
    expect(dashboard.save).not.toHaveBeenCalled()
    expect(state.value).toBe('added')
  })
})
