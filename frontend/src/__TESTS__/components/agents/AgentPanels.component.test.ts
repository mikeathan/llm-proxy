import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import AgentPanels from '../../../components/agents/AgentPanels.vue'
import { PanelsService } from '../../../services/agents/panelsService'
import { ROUTE_NAMES } from '../../../types/routes'
import type { HttpSource, PanelDef, PanelView } from '../../../types/panels'

const panels: PanelDef[] = [
  { id: 'today', title: 'Garmin today', every: 900, pieces: [{ kind: 'number', title: 'Steps', tool: 'source__garmin', args: { read: 'today' }, path: 'answer.totalSteps' }] },
  { id: 'server', title: 'Home server', pieces: [{ kind: 'number', title: 'CPU', tool: 'nodeherder__status', path: 'cpu' }] },
]
const views: Record<string, PanelView> = {
  today: { id: 'today', title: 'Garmin today', every: 900, fetched_at: '', pieces: [{ kind: 'number', title: 'Steps', number: 7412 }] },
  server: { id: 'server', title: 'Home server', every: 60, fetched_at: '', pieces: [{ kind: 'number', title: 'CPU', problem: 'the answer has nothing at "cpu"' }] },
}
const garmin: HttpSource = {
  name: 'garmin', url: 'https://x', host: 'x', enabled: true, auth_kind: 'exchange', has_secret: true, tool: 'source__garmin', category: 'health',
  reads: [{ name: 'today', path: '/t' }, { name: 'week', path: '/w', fields: [{ label: 'Steps', path: '[0].totalSteps' }] }],
  templates: [{ id: 'read-week', title: 'garmin week', panel: { id: '', title: 'garmin week', pieces: [] } }],
}

vi.mock('../../../services/agents/panelsService', () => ({
  PanelsService: {
    list: vi.fn(async () => ({ enabled: true, panels, tools: [] })),
    data: vi.fn(async (id: string) => views[id]),
    add: vi.fn(async (p: PanelDef) => ({ ...p, id: 'copy' })),
    remove: vi.fn(async () => undefined),
    change: vi.fn(async (p: PanelDef) => p),
  },
}))
const ask = vi.hoisted(() => vi.fn())
vi.mock('../../../composables/ui/useAskPanel', () => ({ useAskPanel: () => ({ ask }) }))
vi.mock('../../../services/agents/widgetsService', () => ({ WidgetsService: { drafts: vi.fn(async () => ({ drafts: [], max: 12 })), discardDraft: vi.fn(), code: vi.fn() } }))
const jellyfin: HttpSource = {
  name: 'jellyfin', url: 'https://j', host: 'j', enabled: true, auth_kind: 'header', has_secret: true, tool: 'source__jellyfin', category: 'media',
  reads: [{ name: 'movies', path: '/m' }, { name: 'series', path: '/s' }, { name: 'episodes', path: '/e' }],
}
vi.mock('../../../services/agents/sourcesService', () => ({ SourcesService: { list: vi.fn(async () => ({ enabled: true, sources: [garmin, jellyfin] })) } }))
vi.mock('../../../services/dashboard/dashboardService', () => ({
  DashboardService: { layout: vi.fn(async () => ({ boards: [{ id: 'home', name: 'Home', cards: [{ id: 'panel-today', cols: 6, rows: 1 }] }] })), save: vi.fn(async (l: unknown) => l) },
}))
vi.mock('../../../services/agents/housekeepingService', () => ({
  ChangesService: { list: vi.fn(async () => ({ changes: [] })), undo: vi.fn() },
  IdleService: { list: vi.fn(async () => ({ items: [], idle_after_days: 30 })), keep: vi.fn() },
}))

async function mountPage(query = '?section=panels') {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/agents/:tab?', name: ROUTE_NAMES.agents, component: { template: '<div />' } }, { path: '/:rest(.*)*', component: { template: '<div />' } }] })
  await router.push(`/agents/tools${query}`)
  await router.isReady()
  localStorage.clear()
  const w = mount(AgentPanels, { global: { plugins: [router], stubs: { Icon: true, PanelBuilder: { props: ['panelId', 'source', 'read'], template: '<div data-test="builder-stub">{{ panelId }} {{ source }} {{ read }}</div>' } } } })
  await flushPromises()
  return { w, router }
}

// Each page listens to the shared refresh signal: one left mounted from an earlier test would read the panels too.
enableAutoUnmount(afterEach)

describe('AgentPanels', () => {
  beforeEach(() => vi.clearAllMocks())

  it('lists the panels first as rows that say how each stands, and shows a reading only on Preview', async () => {
    const { w } = await mountPage()
    const rows = w.findAll('[data-test="panel-row"]')
    expect(rows.map((c) => c.attributes('data-health'))).toEqual(['ok', 'failing'])
    expect(rows[0]!.find('[data-test="panel-on-home"]').exists()).toBe(true)
    // Words only for a panel that needs a look; a panel that is fine has its dot.
    expect(rows.map((r) => r.find('[data-test="panel-health"]').exists())).toEqual([false, true])
    // Put on Home is in the row's menu, not a button on every line.
    expect(rows[1]!.find('[data-test="panel-put-on-home"]').exists()).toBe(false)
    await rows[1]!.get('[data-test="panel-menu"]').trigger('click')
    expect(rows[1]!.find('[data-test="panel-put-on-home"]').exists()).toBe(true)
    expect(rows[0]!.findAll('[data-test="panel-origin"]').map((o) => o.text())).toEqual(['garmin · today'])
    expect(rows[0]!.text()).not.toContain('7,412')
    await rows[0]!.get('[data-test="panel-preview-toggle"]').trigger('click')
    expect(rows[0]!.get('[data-test="panel-preview-toggle"]').attributes('aria-expanded')).toBe('true')
    expect(rows[0]!.get('[data-test="panel-row-preview"]').text()).toContain('7,412')
    expect(w.get('#panels-yours').text()).toBe('Your panels · 2')
  })

  it('never clips a row menu: the list keeps its border without hiding what opens past its edge', async () => {
    const { w } = await mountPage()
    // The ⋯ menu is a popover placed under its button; a list that hides overflow cut it in half on the last row.
    expect(w.get('[data-test="panels-list"]').classes()).not.toContain('overflow-hidden')
    expect(w.get('[data-test="panels-sources"] summary').find('[data-test="panels-sources-chevron"]').exists()).toBe(true)
  })

  it('draws the panels as cards when asked, as Home does, and keeps the choice', async () => {
    const { w } = await mountPage()
    await w.get('[data-test="panels-layout"]').findAll('button')[1]!.trigger('click')
    const cards = w.findAll('[data-test="panel-card"]')
    expect(cards).toHaveLength(2)
    expect(cards[0]!.text()).toContain('7,412')
    expect(cards[0]!.find('[data-test="panel-details"]').exists()).toBe(false)
    await flushPromises()
    expect(JSON.parse(localStorage.getItem('admin-ui:agents.panels.layout') ?? '{}')).toEqual({ version: 1, data: 'cards' })
  })

  it('lays each list out on fixed grid columns, so the middle text starts at the same place on every row', async () => {
    const { w } = await mountPage()
    // A content-sized flex cell (sm:basis-auto) let each row start its middle text somewhere else; a shared grid template cannot.
    const cols = (el: Element) => [...el.classList].filter((c) => c.startsWith('sm:grid-cols-'))
    const panelRows = w.findAll('[data-test="panel-row"]').map((r) => r.element.firstElementChild!)
    const sourceRows = w.findAll('[data-test="panels-source"]').map((r) => r.element)
    for (const rows of [panelRows, sourceRows]) {
      expect(rows.length).toBeGreaterThan(1)
      expect(cols(rows[0]!)).toHaveLength(1)
      expect(rows.map(cols)).toEqual(rows.map(() => cols(rows[0]!)))
      expect(rows.some((r) => r.outerHTML.includes('sm:basis-auto'))).toBe(false)
    }
  })

  it('offers one row per source, never one per read: its ready panels to add and Build a panel on that source', async () => {
    const { w } = await mountPage()
    const rows = w.findAll('[data-test="panels-source"]')
    expect(rows.map((r) => r.attributes('data-source'))).toEqual(['garmin', 'jellyfin'])
    expect(rows[0]!.text()).toContain('Health & fitness · 2 reads')
    expect(rows[0]!.findAll('[data-test="panels-source-add"]').map((b) => b.text())).toEqual(['week'])
    const href = rows[1]!.get('[data-test="panels-source-build"]').attributes('href')
    expect(href).toContain('panel=new')
    expect(href).toContain('source=jellyfin')
    expect(href).not.toContain('read=')
    // Folded while there are panels of the owner's own.
    expect(w.get('[data-test="panels-sources"]').attributes('open')).toBeUndefined()
  })

  it('narrows the panels and the sources to a category chip, and to a search', async () => {
    const { w } = await mountPage()
    const chips = w.get('[data-test="panels-chips"]').findAll('button')
    expect(chips.map((c) => c.text())).toEqual(['All', 'Health & fitness', 'Media', 'Other'])
    await chips[2]!.trigger('click')
    expect(w.find('[data-test="panels-none-match"]').exists()).toBe(true)
    expect(w.findAll('[data-test="panels-source"]').map((r) => r.attributes('data-source'))).toEqual(['jellyfin'])
    await chips[3]!.trigger('click')
    expect(w.findAll('[data-test="panel-row"]').map((r) => r.attributes('aria-label'))).toEqual(['Home server'])

    await chips[0]!.trigger('click')
    await w.get('[data-test="panels-search"] input').setValue('garmin')
    expect(w.findAll('[data-test="panel-row"]').map((r) => r.attributes('aria-label'))).toEqual(['Garmin today'])
    expect(w.findAll('[data-test="panels-source"]').map((r) => r.attributes('data-source'))).toEqual(['garmin'])
  })

  it('reads a panel again from its menu, Refresh now, and says when it was last read', async () => {
    const { w } = await mountPage()
    // No reading time yet: the row does not say "updated".
    expect(w.findAll('[data-test="panel-updated"]')).toHaveLength(0)
    const fresh = { ...views.server!, fetched_at: new Date(Date.now() - 5_000).toISOString(), pieces: [{ kind: 'number' as const, title: 'CPU', number: 12 }] }
    vi.mocked(PanelsService.data).mockResolvedValueOnce(fresh)
    const row = () => w.findAll('[data-test="panel-row"]')[1]!
    await row().get('[data-test="panel-menu"]').trigger('click')
    await row().get('[data-test="panel-refresh-now"]').trigger('click')
    await flushPromises()
    expect(PanelsService.data).toHaveBeenLastCalledWith('server', true)
    expect(row().attributes('data-health')).toBe('ok')
    expect(row().get('[data-test="panel-updated"]').text()).toBe('· updated now')
  })

  it('folds what was removed under one line with its count, each row naming when, with Restore', async () => {
    const { ChangesService } = await import('../../../services/agents/housekeepingService')
    const at = (min: number) => new Date(Date.now() - min * 60_000).toISOString()
    vi.mocked(ChangesService.list).mockResolvedValue({ changes: Array.from({ length: 7 }, (_, i) => ({ at: at(i + 1), kind: 'panel' as const, name: `old-${i}`, action: 'removed' as const, undoable: true })) })
    const { w } = await mountPage()
    const box = w.get('[data-test="removed-items"]')
    expect(box.attributes('open')).toBeUndefined()
    expect(box.get('summary').text()).toBe('Recently removed · 7')
    // A long ledger shows the newest few until asked for all.
    expect(box.findAll('[data-test="removed-row"]')).toHaveLength(5)
    expect(box.findAll('[data-test="removed-row"]')[0]!.text()).toContain('1 minute ago')
    await box.get('[data-test="removed-show-all"]').trigger('click')
    expect(box.findAll('[data-test="removed-row"]')).toHaveLength(7)
  })

  it('reads the panels and their data once after its own change, not twice', async () => {
    const { w } = await mountPage()
    vi.mocked(PanelsService.list).mockClear()
    vi.mocked(PanelsService.data).mockClear()
    const row = w.findAll('[data-test="panel-row"]')[0]!
    await row.get('[data-test="panel-menu"]').trigger('click')
    await row.findAll('button').find((b) => b.text() === 'Duplicate')!.trigger('click')
    await flushPromises()
    expect(PanelsService.add).toHaveBeenCalled()
    expect(PanelsService.list).toHaveBeenCalledTimes(1)
    expect(PanelsService.data).toHaveBeenCalledTimes(panels.length)
  })

  it('opens the builder from New panel, in the address', async () => {
    const { w, router } = await mountPage()
    await w.get('[data-test="panels-new"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toMatchObject({ section: 'panels', panel: 'new' })
    expect(w.get('[data-test="builder-stub"]').text()).toBe('new')
  })

  it('has a Widgets chip only when there is one, which shows the widgets and no source', async () => {
    vi.mocked(PanelsService.list).mockResolvedValueOnce({ enabled: true, tools: [], panels: [...panels, { id: 'calc', title: 'Calculator', pieces: [], widget: 'ab12' }] })
    const { w } = await mountPage()
    const chip = w.get('[data-test="panels-chips"]').findAll('button').find((b) => b.text() === 'Widgets')!
    await chip.trigger('click')
    expect(w.findAll('[data-test="panel-row"]').map((r) => r.attributes('aria-label'))).toEqual(['Calculator'])
  })

  it('renames a panel and keeps everything else of it', async () => {
    const { w } = await mountPage()
    await w.findAll('[data-test="panel-menu"]')[0]!.trigger('click')
    await w.get('[data-test="panel-rename"]').trigger('click')
    await w.get('[data-test="panel-title-input"]').setValue('My day')
    await w.get('[data-test="panel-rename-form"]').trigger('submit')
    await flushPromises()
    expect(PanelsService.change).toHaveBeenCalledExactlyOnceWith({ ...panels[0], title: 'My day' })
  })

  it('Build a widget begins the sentence in the assistant beside the page', async () => {
    const { w } = await mountPage()
    await w.get('[data-test="panels-build-widget"]').trigger('click')
    expect(ask).toHaveBeenCalledExactlyOnceWith('Build a widget that ')
  })
})
