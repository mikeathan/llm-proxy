import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PanelCard from '../../../../components/dashboard/cards/PanelCard.vue'
import { usePanelPicks } from '../../../../composables/panels/usePanelPicks'
import { usePanelCards } from '../../../../composables/panels/usePanelCards'
import { ref } from 'vue'
import { DASHBOARD_CARD_ARRANGE, DASHBOARD_CARD_SIZE, DASHBOARD_PANEL_ACTIONS } from '../../../../constants/dashboard'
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
const confirmMock = vi.hoisted(() => vi.fn(async () => true))
vi.mock('../../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm: confirmMock }) }))
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn(), undoable: vi.fn() }
vi.mock('../../../../composables/useToast', () => ({ useToast: () => toast }))

const def: PanelDef = { id: 'tv', title: 'TV', every: 60, pieces: [{ kind: 'number', title: 'Power', tool: 'source__tv', path: 'p' }] }
const view = (over: Partial<PanelView> = {}): PanelView => ({
  id: 'tv', title: 'TV', every: 60, fetched_at: new Date().toISOString(), pieces: [{ kind: 'number', title: 'Power', number: 116, unit: 'W', at: '2026-12-02T17:01:31Z' }], ...over,
})

function mountCard(size: DashboardCardSize = 'lg', arrange = false) {
  const actions = { removeEverywhere: vi.fn(), reloadPanels: vi.fn(async () => {}) }
  const provide = { [DASHBOARD_PANEL_ACTIONS as symbol]: actions, [DASHBOARD_CARD_SIZE as symbol]: ref(size), [DASHBOARD_CARD_ARRANGE as symbol]: ref(arrange) }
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

  describe('a panel with a list to pick from', () => {
    const rooms = (at: number, number: number) => view({ pieces: [{ kind: 'number', title: 'Power', number }], choices: [{ label: 'Room', options: ['Bath', 'Hall', 'Attic'], at }] })
    const select = (w: ReturnType<typeof mountCard>['w']) => w.get('[data-test="panel-choice"]')
    const choose = async (w: ReturnType<typeof mountCard>['w'], at: number) => {
      ;(select(w).element as HTMLSelectElement).selectedIndex = at
      await select(w).trigger('change')
    }
    beforeEach(() => usePanelPicks().keep('tv', []))

    it('reads the panel with the option picked, and remembers it for the next visit', async () => {
      service.data.mockImplementation(async (_id: string, _fresh: boolean, picks: number[] = []) => rooms(picks[0] ?? 0, 100 + (picks[0] ?? 0)))
      const { w } = mountCard()
      await flushPromises()
      expect(service.data).toHaveBeenLastCalledWith('tv', false)
      await choose(w, 1)
      await flushPromises()
      expect(service.data).toHaveBeenLastCalledWith('tv', false, [1])
      expect(w.text()).toContain('101')
      w.unmount()
      mountCard()
      await flushPromises()
      expect(service.data).toHaveBeenLastCalledWith('tv', false, [1])
    })

    it('shows the last option picked whatever order the answers come in', async () => {
      service.data.mockResolvedValue(rooms(0, 100))
      const { w } = mountCard()
      await flushPromises()
      const answers: Record<number, (v: PanelView) => void> = {}
      service.data.mockImplementation((_id: string, _fresh: boolean, picks: number[]) => new Promise((r) => { answers[picks[0]!] = r }))
      await choose(w, 1)
      await choose(w, 2)
      answers[2]!(rooms(2, 102))
      await flushPromises()
      answers[1]!(rooms(1, 101))
      await flushPromises()
      expect(w.text()).toContain('102')
      expect((select(w).element as HTMLSelectElement).selectedIndex).toBe(2)
    })

    it('goes back to the option it shows when the picked one could not be read', async () => {
      service.data.mockResolvedValue(rooms(0, 100))
      const { w } = mountCard()
      await flushPromises()
      service.data.mockRejectedValue(new Error('no'))
      await choose(w, 1)
      await flushPromises()
      expect((select(w).element as HTMLSelectElement).selectedIndex).toBe(0)
      expect(usePanelPicks().picksOf('tv')).toEqual([])
    })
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

  // Removing a part of a card (plan dashboard-cards-redesign, P2): quiet until the board is being edited, one press, Undo on the notice.
  describe('removing a piece', () => {
    const two: PanelDef = { id: 'tv', title: 'TV', every: 60, pieces: [
      { kind: 'status', title: 'Prices fresh?', tool: 'source__tv', path: 's' },
      { kind: 'number', title: 'Stations', tool: 'source__tv', path: 'n' },
    ] }
    const twoView = view({ pieces: [{ kind: 'status', title: 'Prices fresh?', value: 'fresh', ok: true }, { kind: 'number', title: 'Stations', number: 100 }] })
    beforeEach(() => {
      usePanelCards().panels.value = [two]
      service.data.mockResolvedValue(twoView)
    })

    it('shows no remove buttons while the board is not being edited', async () => {
      const { w } = mountCard('lg', false)
      await flushPromises()
      expect(w.find('[data-test="piece-remove"]').exists()).toBe(false)
    })

    it('saves the panel without that piece at once, and says so with an Undo', async () => {
      const { w } = mountCard('lg', true)
      await flushPromises()
      const first = w.findAll('[data-test="piece-remove"]')[0]!
      expect(first.attributes('aria-label')).toBe('Remove Prices fresh? from the panel (everywhere it is shown)')
      await first.trigger('click')
      await flushPromises()
      expect(confirmMock).not.toHaveBeenCalled()
      expect(service.change).toHaveBeenCalledWith(expect.objectContaining({ id: 'tv', pieces: [expect.objectContaining({ title: 'Stations' })] }))
    })

    it('removes the piece pressed, not the one in the same place on screen', async () => {
      usePanelCards().panels.value = [{ ...two, pieces: [two.pieces[1]!, two.pieces[0]!] }]
      service.data.mockResolvedValue(view({ pieces: [twoView.pieces[1]!, twoView.pieces[0]!] }))
      const { w } = mountCard('lg', true)
      await flushPromises()
      // On screen the status (saved second) is drawn first.
      await w.get('[aria-label="Remove Prices fresh? from the panel (everywhere it is shown)"]').trigger('click')
      await flushPromises()
      expect(service.change).toHaveBeenCalledWith(expect.objectContaining({ pieces: [expect.objectContaining({ title: 'Stations' })] }))
    })

    it('asks before deleting the panel when the last piece is removed, and saves nothing empty', async () => {
      usePanelCards().panels.value = [def]
      service.data.mockResolvedValue(view())
      const { w, actions } = mountCard('lg', true)
      await flushPromises()
      await w.get('[data-test="piece-remove"]').trigger('click')
      await flushPromises()
      expect(confirmMock).toHaveBeenCalledTimes(1)
      expect(service.change).not.toHaveBeenCalled()
      expect(service.remove).toHaveBeenCalledWith('tv')
      expect(actions.removeEverywhere).toHaveBeenCalled()
    })

    it('keeps the panel when the last piece is not confirmed away', async () => {
      confirmMock.mockResolvedValueOnce(false)
      usePanelCards().panels.value = [def]
      service.data.mockResolvedValue(view())
      const { w } = mountCard('lg', true)
      await flushPromises()
      await w.get('[data-test="piece-remove"]').trigger('click')
      await flushPromises()
      expect(service.remove).not.toHaveBeenCalled()
    })

    it('says the panel was not changed when the save fails', async () => {
      service.change.mockRejectedValueOnce(new Error('nope'))
      const { w } = mountCard('lg', true)
      await flushPromises()
      await w.findAll('[data-test="piece-remove"]')[0]!.trigger('click')
      await flushPromises()
      expect(toast.error).toHaveBeenCalled()
    })
  })

  it('runs a widget instead of pieces, with Start again and no refresh, and its settings change or delete it', async () => {
    usePanelCards().panels.value = [{ id: 'tv', title: 'Calculator', every: 60, manual: true, pieces: [], widget: 'ab12' }]
    service.data.mockResolvedValue(view({ title: 'Calculator', pieces: [], widget: 'ab12' }))
    useLastWorkspace().remember('ws')
    const restart = vi.fn()
    const w = mount(PanelCard, {
      props: { panelId: 'tv' },
      global: { stubs: { Icon: true, WidgetBody: { props: ['widget'], template: '<i data-test="body">{{ widget }}</i>', methods: { restart } } }, provide: { [DASHBOARD_PANEL_ACTIONS as symbol]: { removeEverywhere: vi.fn(), reloadPanels: vi.fn(async () => {}) } } },
    })
    await flushPromises()
    expect(w.get('[data-test="body"]').text()).toBe('ab12')
    expect(w.find('[data-test="panel-card-refresh"]').exists()).toBe(false)
    await w.get('[data-test="widget-card-restart"]').trigger('click')
    expect(restart).toHaveBeenCalled()
    usePanelCards().panels.value = [{ id: 'tv', title: 'Calculator', every: 60, manual: true, pieces: [], widget: 'cd34' }]
    await flushPromises()
    expect(w.get('[data-test="body"]').text(), 'a changed widget runs its new code in the card that is open').toBe('cd34')
    await w.get('[data-test="widget-card-settings"]').trigger('click')
    expect(w.find('[data-test="widget-card-delete"]').exists()).toBe(true)
    await w.get('[data-test="widget-card-change"]').trigger('click')
    expect(useAskPanel().pending.value).toContain('panel id tv')
    useLastWorkspace().forget('ws')
  })

  it('gives a widget exactly its saved readings, with the panel foot, and reads again when it is changed', async () => {
    const piece = (title: string) => ({ kind: 'number' as const, title, tool: 'source__pc' })
    const saved = { id: 'gauge', title: 'Gauge', every: 60, pieces: [piece('CPU')], widget: 'ab12' }
    usePanelCards().panels.value = [saved]
    service.data.mockResolvedValue(view({ title: 'Gauge', manual: false, pieces: [{ kind: 'number', title: 'CPU', number: 52 }, { kind: 'number', title: 'Old', number: 1 }], widget: 'ab12' }))
    const w = mount(PanelCard, {
      props: { panelId: 'gauge' },
      global: { stubs: { Icon: true, PieceWatch: true, WidgetBody: { props: ['widget', 'readings'], template: '<i data-test="body">{{ readings.map((r) => r.title + "=" + r.number).join() }}</i>' } } },
    })
    await flushPromises()
    expect(w.get('[data-test="body"]').text()).toBe('CPU=52')
    expect(w.find('[data-test="panel-card-refresh"]').exists()).toBe(true)
    expect(w.find('[data-test="widget-card-footer"]').exists()).toBe(false)
    const asked = service.data.mock.calls.length
    service.data.mockResolvedValue(view({ title: 'Gauge', manual: false, pieces: [{ kind: 'number', title: 'GPU', problem: 'it did not answer' }], widget: 'cd34' }))
    usePanelCards().panels.value = [{ ...saved, pieces: [piece('GPU')], widget: 'cd34' }]
    await flushPromises()
    expect(service.data.mock.calls.length).toBe(asked + 1)
    expect(w.get('[data-test="widget-reading-problem"]').text()).toBe('GPU: it did not answer')
  })
})
