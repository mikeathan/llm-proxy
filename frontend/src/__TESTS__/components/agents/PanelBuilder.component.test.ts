import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import PanelBuilder from '../../../components/agents/PanelBuilder.vue'
import { PanelsService } from '../../../services/agents/panelsService'
import { SourcesService } from '../../../services/agents/sourcesService'
import { DashboardService } from '../../../services/dashboard/dashboardService'
import { ROUTE_NAMES } from '../../../types/routes'
import type { HttpSource, PanelDef } from '../../../types/panels'

const garmin: HttpSource = {
  name: 'garmin', url: 'https://x', host: 'x', enabled: true, auth_kind: 'exchange', has_secret: true, tool: 'source__garmin', every: 900,
  reads: [{ name: 'today', path: '/t' }, { name: 'week', path: '/w' }],
}
const week = [
  { calendarDate: '2026-12-10', totalSteps: 9120, sleepingSeconds: 25000 },
  { calendarDate: '2026-12-11', totalSteps: 6004, sleepingSeconds: 26000 },
]
const saved: PanelDef = { id: 'today', title: 'Garmin today', every: 900, pieces: [{ kind: 'number', title: 'Steps', tool: 'source__garmin', args: { read: 'today' }, path: 'answer.totalSteps' }] }

vi.mock('../../../services/agents/sourcesService', () => ({
  SourcesService: {
    list: vi.fn(async () => ({ enabled: true, sources: [garmin] })),
    test: vi.fn(async () => ({ ok: true, read: 'week', asked: '/w?start=2026-12-10', size: 200, answer: week })),
  },
}))
vi.mock('../../../services/agents/panelsService', () => ({
  PanelsService: {
    list: vi.fn(async () => ({ enabled: true, panels: [saved], tools: [] })),
    preview: vi.fn(async (p: PanelDef) => ({ id: '', title: p.title, every: 60, fetched_at: '', pieces: p.pieces.map((x) => ({ kind: x.kind, title: x.title, number: 1 })) })),
    add: vi.fn(async (p: PanelDef) => ({ ...p, id: 'garmin-week' })),
    change: vi.fn(async (p: PanelDef) => p),
  },
}))
vi.mock('../../../services/dashboard/dashboardService', () => ({
  DashboardService: { layout: vi.fn(async () => ({ boards: [] })), save: vi.fn(async (l: unknown) => l) },
}))

async function mountBuilder(props: { panelId: string; source?: string; read?: string }) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/agents/:tab?', name: ROUTE_NAMES.agents, component: { template: '<div />' } }] })
  await router.push('/agents/tools?section=panels&panel=' + props.panelId)
  await router.isReady()
  const w = mount(PanelBuilder, { props, global: { plugins: [router], stubs: { Icon: true } } })
  await flushPromises()
  return { w, router }
}

describe('PanelBuilder', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.useFakeTimers()
  })
  afterEach(() => vi.useRealTimers())

  it('reads a source once, adds the values clicked as pieces that read the answer, previews them and saves the panel on Home', async () => {
    const { w, router } = await mountBuilder({ panelId: 'new', source: 'garmin', read: 'week' })
    await w.get('[data-test="builder-read-it"]').trigger('click')
    await flushPromises()
    expect(SourcesService.test).toHaveBeenCalledWith({ name: 'garmin', read: 'week' })

    await w.get('[data-test="answer-table-toggle"]').trigger('click')
    await w.findAll('[data-test="answer-cell"]')[4]!.trigger('click') // row 2, totalSteps
    await w.get('[data-test="answer-column-chart"]').trigger('click') // totalSteps, by calendarDate
    const pieces = w.findAll('[data-test="builder-piece"]')
    expect(pieces).toHaveLength(2)
    expect((w.get('[data-test="builder-title"]').element as HTMLInputElement).value).toBe('garmin week')

    vi.advanceTimersByTime(700)
    await flushPromises()
    expect(PanelsService.preview).toHaveBeenCalledTimes(1)
    expect(w.get('[data-test="builder-preview"]').text()).toContain('Total steps')

    // A faster refresh than the source allows is said, not refused.
    await w.get('[data-test="builder-refresh"]').setValue('60')
    expect(w.get('[data-test="builder-floor"]').text()).toContain('garmin is read at most every 15 min')

    await w.get('[data-test="builder-save"]').trigger('click')
    await flushPromises()
    const sent = vi.mocked(PanelsService.add).mock.calls[0]![0]
    expect(sent.pieces).toEqual([
      { kind: 'number', title: 'Total steps', tool: 'source__garmin', args: { read: 'week' }, path: 'answer[1].totalSteps' },
      { kind: 'chart', title: 'Total steps', tool: 'source__garmin', args: { read: 'week' }, path: 'answer', x: 'calendarDate', value: 'totalSteps' },
    ])
    expect(DashboardService.save).toHaveBeenCalled()
    expect(router.currentRoute.value.query.panel).toBeUndefined()
  })

  it('edits a saved panel: a piece relabelled, and Save changes the panel in place', async () => {
    const { w } = await mountBuilder({ panelId: 'today' })
    expect(w.findAll('[data-test="builder-piece"]')).toHaveLength(1)
    expect(w.find('[data-test="builder-put-on-home"]').exists()).toBe(false)
    await w.get('[data-test="builder-piece-title"]').setValue('Steps today')
    await w.get('[data-test="builder-save"]').trigger('click')
    await flushPromises()
    expect(PanelsService.change).toHaveBeenCalledWith(expect.objectContaining({ id: 'today', pieces: [expect.objectContaining({ title: 'Steps today' })] }))
    expect(PanelsService.add).not.toHaveBeenCalled()
  })

  it('asks for a title instead of saving a panel without one', async () => {
    const { w } = await mountBuilder({ panelId: 'today' })
    await w.get('[data-test="builder-title"]').setValue('  ')
    await w.get('[data-test="builder-save"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="builder-error"]').text()).toBe('Give the panel a title.')
    expect(PanelsService.change).not.toHaveBeenCalled()
  })
})
