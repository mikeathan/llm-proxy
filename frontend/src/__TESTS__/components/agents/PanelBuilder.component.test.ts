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
    list: vi.fn(async () => ({ enabled: true, sources: [garmin, { ...garmin, name: 'strava', tool: 'source__strava', reads: [{ name: 'week', path: '/w' }] }] })),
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

  it('opens a saved panel on the source and read its first piece reads, and reads it at once', async () => {
    const { w } = await mountBuilder({ panelId: 'today' })
    expect((w.get('[data-test="builder-source"]').element as HTMLSelectElement).value).toBe('garmin')
    expect(SourcesService.test).toHaveBeenCalledWith({ name: 'garmin', read: 'today' })
    expect(w.get('[data-test="builder-read-item"][data-read="today"]').attributes('aria-current')).toBe('true')
  })

  it('reads a source once, adds the values clicked as pieces that read the answer, previews them and saves the panel on Home', async () => {
    const { w, router } = await mountBuilder({ panelId: 'new', source: 'garmin', read: 'week' })
    await w.get('[data-test="builder-read-item"][data-read="week"]').trigger('click')
    await flushPromises()
    expect(SourcesService.test).toHaveBeenCalledWith({ name: 'garmin', read: 'week' })

    // A list of objects opens as a table.
    expect(w.get('[data-test="answer-table-toggle"]').attributes('aria-pressed')).toBe('true')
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

  it('holds values from several reads of one source: the read list counts them, each piece says its read, and the title follows', async () => {
    const { w } = await mountBuilder({ panelId: 'new', source: 'garmin' })
    expect(w.findAll('[data-test="builder-read-item"]').map((r) => r.attributes('data-read'))).toEqual(['today', 'week'])
    expect(w.get('[data-test="builder-several"]').text()).toContain('several reads')

    vi.mocked(SourcesService.test).mockResolvedValueOnce({ ok: true, read: 'today', answer: { totalSteps: 7412 } })
    await w.get('[data-test="builder-read-item"][data-read="today"]').trigger('click')
    await flushPromises()
    await w.get('[data-test="answer-leaf"]').trigger('click')
    expect((w.get('[data-test="builder-title"]').element as HTMLInputElement).value).toBe('garmin today')

    // Opening another read keeps the pieces already picked, and its first value joins them.
    await w.get('[data-test="builder-read-item"][data-read="week"]').trigger('click')
    await flushPromises()
    await w.findAll('[data-test="answer-cell"]')[1]!.trigger('click')
    expect(w.findAll('[data-test="builder-piece-origin"]').map((o) => o.text())).toEqual(['garmin · today', 'garmin · week'])
    expect(w.get('[data-test="builder-read-item"][data-read="today"]').text()).toContain('1 picked')
    expect(w.get('[data-test="builder-read-item"][data-read="week"]').attributes('aria-current')).toBe('true')
    expect((w.get('[data-test="builder-title"]').element as HTMLInputElement).value).toBe('garmin')

    // A title the owner typed is kept.
    await w.get('[data-test="builder-title"]').setValue('My day')
    await w.findAll('[data-test="builder-piece-remove"]')[0]!.trigger('click')
    expect((w.get('[data-test="builder-title"]').element as HTMLInputElement).value).toBe('My day')
  })

  it('shows the answer of the read chosen last when two reads come back out of order', async () => {
    let finishToday: (v: unknown) => void = () => undefined
    vi.mocked(SourcesService.test).mockImplementationOnce(() => new Promise((r) => { finishToday = r as (v: unknown) => void }))
    const { w } = await mountBuilder({ panelId: 'new', source: 'garmin' })
    await w.get('[data-test="builder-read-item"][data-read="today"]').trigger('click')
    await w.get('[data-test="builder-read-item"][data-read="week"]').trigger('click')
    await flushPromises()
    finishToday({ ok: true, read: 'today', answer: { totalSteps: 1 } })
    await flushPromises()
    expect(w.find('[data-test="answer-table-toggle"]').exists()).toBe(true)
  })

  it('drops the answer of a read still on its way when the source changes, even to a read of the same name', async () => {
    let finish: (v: unknown) => void = () => undefined
    vi.mocked(SourcesService.test).mockImplementationOnce(() => new Promise((r) => { finish = r as (v: unknown) => void }))
    const { w } = await mountBuilder({ panelId: 'new', source: 'garmin' })
    await w.get('[data-test="builder-read-item"][data-read="week"]').trigger('click')
    await w.get('[data-test="builder-source"]').setValue('strava')
    finish({ ok: true, read: 'week', answer: week })
    await flushPromises()
    expect(w.find('[data-test="read-explorer"]').exists()).toBe(false)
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
