import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import AgentPanels from '../../../components/agents/AgentPanels.vue'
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
  name: 'garmin', url: 'https://x', host: 'x', enabled: true, auth_kind: 'exchange', has_secret: true, tool: 'source__garmin',
  reads: [{ name: 'today', path: '/t' }, { name: 'week', path: '/w', fields: [{ label: 'Steps', path: '[0].totalSteps' }] }],
  templates: [{ id: 'read-week', title: 'garmin week', panel: { id: '', title: 'garmin week', pieces: [] } }],
}

vi.mock('../../../services/agents/panelsService', () => ({
  PanelsService: {
    list: vi.fn(async () => ({ enabled: true, panels, tools: [] })),
    data: vi.fn(async (id: string) => views[id]),
    add: vi.fn(async (p: PanelDef) => ({ ...p, id: 'copy' })),
    remove: vi.fn(async () => undefined),
  },
}))
vi.mock('../../../services/agents/sourcesService', () => ({ SourcesService: { list: vi.fn(async () => ({ enabled: true, sources: [garmin] })) } }))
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
  const w = mount(AgentPanels, { global: { plugins: [router], stubs: { Icon: true, PanelBuilder: { props: ['panelId', 'source', 'read'], template: '<div data-test="builder-stub">{{ panelId }} {{ source }} {{ read }}</div>' } } } })
  await flushPromises()
  return { w, router }
}

describe('AgentPanels', () => {
  beforeEach(() => vi.clearAllMocks())

  it('draws each panel as Home does and says how it stands and whether it is on Home', async () => {
    const { w } = await mountPage()
    const cards = w.findAll('[data-test="panel-card"]')
    expect(cards.map((c) => c.attributes('data-health'))).toEqual(['ok', 'failing'])
    expect(cards[0]!.text()).toContain('7,412')
    expect(cards[0]!.find('[data-test="panel-on-home"]').exists()).toBe(true)
    expect(cards[1]!.find('[data-test="panel-put-on-home"]').exists()).toBe(true)
    expect(cards[0]!.findAll('[data-test="panel-origin"]').map((o) => o.text())).toEqual(['garmin · today'])
    // The tool calls are not on the card until Details is asked for.
    expect(cards[0]!.find('[data-test="panel-details"]').exists()).toBe(false)
  })

  it('offers each source\'s ready panels, and each read with nothing picked links to the builder on that read', async () => {
    const { w } = await mountPage()
    const offers = w.findAll('[data-test="panels-offer"]')
    expect(offers.map((o) => o.attributes('data-kind'))).toEqual(['ready', 'unpicked'])
    expect(offers[1]!.text()).toContain('garmin · today')
    const href = offers[1]!.get('[data-test="panels-offer-open"]').attributes('href')
    expect(href).toContain('panel=new')
    expect(href).toContain('source=garmin')
    expect(href).toContain('read=today')
  })

  it('opens the builder from New panel, in the address', async () => {
    const { w, router } = await mountPage()
    await w.get('[data-test="panels-new"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toMatchObject({ section: 'panels', panel: 'new' })
    expect(w.get('[data-test="builder-stub"]').text()).toBe('new')
  })
})
