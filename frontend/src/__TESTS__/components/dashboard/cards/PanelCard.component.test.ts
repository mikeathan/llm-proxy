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
const sources = vi.hoisted(() => ({ showAs: vi.fn() }))
vi.mock('../../../../services/agents/sourcesService', () => ({ SourcesService: sources }))
const confirmMock = vi.fn()
vi.mock('../../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm: confirmMock }) }))
const toast = { success: vi.fn(), error: vi.fn() }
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

  it('offers Show as on a raw number of a table, saves the choice on the source and reads again', async () => {
    const show = { source: 'jellyfin', read: 'movies', field: 'Runtime', current: 'as-is', options: [{ id: 'as-is', label: 'As it is' }, { id: 'min-from-ticks', label: 'Minutes (from ticks)' }] }
    service.data.mockResolvedValue(view({ pieces: [{ kind: 'table', title: 'Films', columns: ['Title', 'Min'], rows: [['Alien', '71418880000']], shows: [null, show] }] }))
    sources.showAs.mockResolvedValue({ show: 'min-from-ticks' })
    const { w } = mountCard()
    await flushPromises()
    const boxes = w.findAll('[data-test="column-show-as"]')
    expect(boxes).toHaveLength(1)
    await boxes[0]!.setValue('min-from-ticks')
    await flushPromises()
    expect(sources.showAs).toHaveBeenCalledWith({ source: 'jellyfin', read: 'movies', field: 'Runtime', show: 'min-from-ticks' })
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

  it('deletes the panel and takes its card off every board, after asking', async () => {
    confirmMock.mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    const { w, actions } = mountCard()
    await flushPromises()
    await w.get('[data-test="panel-card-settings"]').trigger('click')
    await w.get('[data-test="panel-card-delete"]').trigger('click')
    await flushPromises()
    expect(service.remove).not.toHaveBeenCalled()
    await w.get('[data-test="panel-card-delete"]').trigger('click')
    await flushPromises()
    expect(service.remove).toHaveBeenCalledWith('tv')
    expect(actions.removeEverywhere).toHaveBeenCalledWith('panel-tv')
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
