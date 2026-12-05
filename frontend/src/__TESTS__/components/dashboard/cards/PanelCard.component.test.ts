import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PanelCard from '../../../../components/dashboard/cards/PanelCard.vue'
import { usePanelCards } from '../../../../composables/panels/usePanelCards'
import { ref } from 'vue'
import { DASHBOARD_CARD_SIZE, DASHBOARD_PANEL_ACTIONS } from '../../../../constants/dashboard'
import type { DashboardCardSize } from '../../../../types/dashboard'
import type { PanelDef, PanelView } from '../../../../types/panels'
import { useAskPanel } from '../../../../composables/ui/useAskPanel'
import { useLastWorkspace } from '../../../../composables/ui/useLastWorkspace'
import { memoryStorage } from '../../../helpers/memoryStorage'

const service = vi.hoisted(() => ({ list: vi.fn(), data: vi.fn(), change: vi.fn(), remove: vi.fn(), add: vi.fn(), preview: vi.fn() }))
vi.mock('../../../../services/agents/panelsService', () => ({ PanelsService: service }))
const ledger = vi.hoisted(() => ({ list: vi.fn(), undo: vi.fn() }))
vi.mock('../../../../services/agents/housekeepingService', () => ({
  ChangesService: ledger,
  IdleService: { list: vi.fn(async () => ({ items: [], idle_after_days: 30 })), keep: vi.fn() },
  WatchesService: { list: vi.fn(async () => ({ enabled: true, watches: [], channels: [], max: 20 })), add: vi.fn(), remove: vi.fn() },
}))
vi.mock('../../../../services/agents/sourcesService', () => ({ SourcesService: { list: vi.fn(async () => ({ enabled: true, sources: [] })) } }))
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn(), undoable: vi.fn() }
vi.mock('../../../../composables/useToast', () => ({ useToast: () => toast }))

const def: PanelDef = { id: 'tv', title: 'TV', every: 60, pieces: [{ kind: 'number', title: 'Power', tool: 'source__tv', path: 'p' }] }
const view = (over: Partial<PanelView> = {}): PanelView => ({
  id: 'tv', title: 'TV', every: 60, fetched_at: new Date().toISOString(), pieces: [{ kind: 'number', title: 'Power', number: 116, unit: 'W', at: '2026-12-02T17:01:31Z' }], ...over,
})

function mountCard(size: DashboardCardSize = 'lg') {
  const actions = { removeEverywhere: vi.fn(), reloadPanels: vi.fn(async () => {}) }
  const provide = { [DASHBOARD_PANEL_ACTIONS as symbol]: actions, [DASHBOARD_CARD_SIZE as symbol]: ref(size) }
  const w = mount(PanelCard, { props: { panelId: 'tv' }, global: { stubs: { Icon: true }, provide } })
  return { w, actions }
}

describe('PanelCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    usePanelCards().panels.value = [def]
    service.data.mockResolvedValue(view())
    service.change.mockImplementation(async (p: PanelDef) => p)
    service.remove.mockResolvedValue(undefined)
    ledger.list.mockResolvedValue({ changes: [] })
  })

  it('says when it was read, how often, and the reading time of a piece', async () => {
    const { w } = mountCard()
    await flushPromises()
    expect(w.get('[data-test="panel-card-footer"]').text()).toContain('Every minute')
    expect(w.get('[data-test="piece-at"]').text()).toMatch(/^as of /)
  })

  it('keeps a narrow card to its reading: the footer drops how often and its buttons become icons with names', async () => {
    const { w } = mountCard('xs')
    await flushPromises()
    const footer = w.get('[data-test="panel-card-footer"]')
    expect(footer.text()).not.toContain('Every minute')
    expect(w.get('[data-test="panel-card-refresh"]').attributes('aria-label')).toBe('Refresh')
    expect(w.get('[data-test="panel-card-settings"]').attributes('aria-label')).toBe('Settings')
    await w.get('[data-test="panel-card-refresh"]').trigger('click')
    expect(service.data).toHaveBeenLastCalledWith('tv', true)
  })

  it('asks for a fresh read on Refresh', async () => {
    const { w } = mountCard()
    await flushPromises()
    await w.get('[data-test="panel-card-refresh"]').trigger('click')
    expect(service.data).toHaveBeenLastCalledWith('tv', true)
  })

  it('saves a refresh choice as a panel change', async () => {
    const { w, actions } = mountCard()
    await flushPromises()
    await w.get('[data-test="panel-card-settings"]').trigger('click')
    await w.get('[data-test="panel-card-refresh-choice"]').setValue('manual')
    await w.get('[data-test="panel-card-settings-form"]').trigger('submit')
    await flushPromises()
    expect(service.change).toHaveBeenCalledWith(expect.objectContaining({ id: 'tv', manual: true }))
    expect(actions.reloadPanels).toHaveBeenCalled()
  })

  it('offers a slower refresh than an hour, in the one list', async () => {
    const { w } = mountCard()
    await flushPromises()
    await w.get('[data-test="panel-card-settings"]').trigger('click')
    const labels = w.findAll('[data-test="panel-card-refresh-choice"] option').map((o) => o.text())
    expect(labels).toEqual(['When I open it', 'Every minute', 'Every 5 minutes', 'Every 15 minutes', 'Every 30 minutes', 'Every hour', 'Every 6 hours', 'Once a day'])
  })

  it('keeps a period no choice names (the assistant drafted two minutes): said plainly, offered in place, and saving leaves it as it is', async () => {
    usePanelCards().panels.value = [{ ...def, every: 120 }]
    service.data.mockResolvedValue(view({ every: 120 }))
    const { w } = mountCard()
    await flushPromises()
    expect(w.get('[data-test="panel-card-footer"]').text()).toContain('Every 2 minutes')
    await w.get('[data-test="panel-card-settings"]').trigger('click')
    const labels = w.findAll('[data-test="panel-card-refresh-choice"] option').map((o) => o.text())
    expect(labels.slice(0, 3)).toEqual(['When I open it', 'Every minute', 'Every 2 minutes'])
    await w.get('[data-test="panel-card-settings-form"]').trigger('submit')
    await flushPromises()
    expect(service.change).toHaveBeenCalledWith(expect.objectContaining({ id: 'tv', every: 120 }))
  })

  it('deletes the panel at once, takes its card off every board, and the notice undoes exactly that change and puts the card back', async () => {
    let removed = false
    ledger.list.mockImplementation(async () => ({ changes: removed ? [{ at: 'T2', kind: 'panel', name: 'tv', action: 'removed', undoable: true }] : [] }))
    service.remove.mockImplementation(async () => { removed = true })
    ledger.undo.mockResolvedValue({ undone: 'The panel "tv" was added back.' })
    const { w, actions } = mountCard()
    const putBack = vi.fn()
    actions.removeEverywhere.mockReturnValue(putBack)
    await flushPromises()
    await w.get('[data-test="panel-card-settings"]').trigger('click')
    await w.get('[data-test="panel-card-delete"]').trigger('click')
    await flushPromises()
    expect(service.remove).toHaveBeenCalledWith('tv')
    expect(actions.removeEverywhere).toHaveBeenCalledWith('panel-tv')
    expect(toast.undoable).toHaveBeenCalledWith('TV is deleted', expect.any(Function))
    expect(putBack).not.toHaveBeenCalled()
    await toast.undoable.mock.calls[0]![1]()
    await flushPromises()
    expect(ledger.undo).toHaveBeenCalledWith(expect.objectContaining({ at: 'T2', kind: 'panel', name: 'tv' }))
    expect(putBack).toHaveBeenCalled()
  })

  it('says a saved setting with an Undo only when the save really changed the panel', async () => {
    let at = 'T1'
    ledger.list.mockImplementation(async () => ({ changes: [{ at, kind: 'panel', name: 'tv', action: 'changed', undoable: true }] }))
    service.change.mockImplementation(async (p: PanelDef) => p)
    const { w } = mountCard()
    await flushPromises()
    await w.get('[data-test="panel-card-settings"]').trigger('click')
    await w.get('[data-test="panel-card-settings-form"]').trigger('submit')
    await flushPromises()
    expect(toast.undoable).not.toHaveBeenCalled()
    expect(toast.success).toHaveBeenCalledWith('Setting saved')
    at = 'T2'
    ledger.list.mockImplementation(async () => ({ changes: [{ at, kind: 'panel', name: 'tv', action: 'changed', undoable: true }] }))
    await w.get('[data-test="panel-card-settings"]').trigger('click')
    service.change.mockImplementationOnce(async (p: PanelDef) => { at = 'T3'; return p })
    ledger.list.mockImplementation(async () => ({ changes: [{ at, kind: 'panel', name: 'tv', action: 'changed', undoable: true }] }))
    await w.get('[data-test="panel-card-settings-form"]').trigger('submit')
    await flushPromises()
    expect(toast.undoable).toHaveBeenCalledWith('Setting saved', expect.any(Function))
  })
})

describe('PanelCard buttons', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    usePanelCards().panels.value = [def]
  })

  it('shows a button for each of the panel\'s actions, and none when it has none', async () => {
    service.data.mockResolvedValue(view({ actions: [{ label: 'Restart', tool: 'mcp__nh__restart' }] }))
    const { w } = mountCard()
    await flushPromises()
    expect(w.get('[data-test="panel-action"]').text()).toBe('Restart')
    service.data.mockResolvedValue(view())
    const other = mountCard()
    await flushPromises()
    expect(other.w.find('[data-test="panel-actions"]').exists()).toBe(false)
  })

  describe('Fix with the assistant', () => {
    const failing = () => view({ pieces: [{ kind: 'number', title: 'Power', problem: 'the answer has nothing at "p"' }] })
    const openSettings = async (v: PanelView) => {
      service.data.mockResolvedValue(v)
      const { w } = mountCard()
      await flushPromises()
      await w.get('[data-test="panel-card-settings"]').trigger('click')
      return w
    }
    beforeEach(() => {
      vi.stubGlobal('localStorage', memoryStorage())
      useLastWorkspace().remember('workspace-1')
      useAskPanel().hide()
      useAskPanel().pending.value = ''
    })

    it('is only in the settings, beside Delete, and only when a piece shows a problem', async () => {
      service.data.mockResolvedValue(failing())
      const { w } = mountCard()
      await flushPromises()
      expect(w.find('[data-test="panel-card-fix"]').exists()).toBe(false)
      await w.get('[data-test="panel-card-settings"]').trigger('click')
      expect(w.get('[data-test="panel-card-fix"]').text()).toBe('Fix with the assistant')
    })

    it('is not offered for a healthy card or for a reading kept while the sensor is quiet', async () => {
      expect((await openSettings(view())).find('[data-test="panel-card-fix"]').exists()).toBe(false)
      const kept = view({ pieces: [{ kind: 'number', title: 'Power', number: 9, kept: 'nothing yet today' }] })
      expect((await openSettings(kept)).find('[data-test="panel-card-fix"]').exists()).toBe(false)
    })

    it('puts a sentence with the panel id in the assistant, without the problem text, and closes the settings', async () => {
      const w = await openSettings(failing())
      await w.get('[data-test="panel-card-fix"]').trigger('click')
      const { open, pending } = useAskPanel()
      expect(open.value).toBe(true)
      expect(pending.value).toBe('My "TV" dashboard card (panel id tv) shows an error. Check what is saved and fix it.')
      expect(pending.value).not.toContain('nothing at')
      expect(w.find('[data-test="panel-card-settings-form"]').exists()).toBe(false)
    })

    it('is not offered when no workspace is known to ask in', async () => {
      useLastWorkspace().forget('workspace-1')
      expect((await openSettings(failing())).find('[data-test="panel-card-fix"]').exists()).toBe(false)
    })
  })
})
