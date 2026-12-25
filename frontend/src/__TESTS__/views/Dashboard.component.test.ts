import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { memoryStorage } from '../helpers/memoryStorage'
import type { DashboardCardDef, DashboardLayout } from '../../types/dashboard'

const service = vi.hoisted(() => ({ layout: vi.fn(), save: vi.fn(), reset: vi.fn() }))
vi.mock('../../services/dashboard/dashboardService', () => ({ DashboardService: service }))
const stacksService = vi.hoisted(() => ({ list: vi.fn() }))
const panelsService = vi.hoisted(() => ({ list: vi.fn() }))
vi.mock('../../services/agents/panelsService', () => ({ PanelsService: panelsService }))
vi.mock('../../services/stacks/stacksService', () => ({ StacksService: stacksService }))
// The Newsroom's dots read two counts; each test sets them.
const counts = vi.hoisted(() => ({ alerts: vi.fn(), latest: vi.fn() }))
vi.mock('../../services/newsroom/newsroomService', () => ({ NewsroomService: { alertCounts: counts.alerts } }))
vi.mock('../../services/newsroom/briefService', () => ({ BriefService: { latest: counts.latest } }))
// The Newsroom's two boards are pages (ADR-0089); stand-ins show which one is drawn.
vi.mock('../../components/dashboard/boardViews', () => {
  const page = (name: string) => defineComponent({ setup: () => () => h('p', { 'data-test': 'fake-view' }, name) })
  return { BOARD_VIEWS: { 'newsroom-brief': { component: page('the brief'), wide: true }, 'newsroom-feed': { component: page('the feed'), wide: false } } }
})

// Two cards stand in for the catalogue: the view places cards, it does not read their data.
vi.mock('../../components/dashboard/cardRegistry', () => {
  const fake = (name: string) => defineComponent({ setup: () => () => h('p', { 'data-test': 'fake-card' }, name) })
  const defs = [
    { id: 'assistant-recent', source: 'assistant', title: 'Recent conversations', component: fake('recent body'), cols: 4, rows: 1, control: () => ({ name: 'dashboard' }) },
    { id: 'host-health', source: 'host', title: 'Host health', component: fake('host body'), cols: 12, rows: 1, control: () => ({ name: 'dashboard' }) },
    { id: 'radio-around', source: 'radio', title: 'Around you', component: fake('radar body'), cols: 4, rows: 1, control: () => ({ name: 'dashboard' }) },
    { id: 'reminders', source: 'reminders', title: 'Reminders', component: fake('reminders body'), cols: 4, rows: 1, control: () => ({ name: 'dashboard' }) },
  ] as unknown as DashboardCardDef[]
  return { CARD_DEFS: defs, CARD_DEFS_BY_ID: new Map(defs.map((d) => [d.id, d])), KNOWN_CARD_IDS: new Set(defs.map((d) => d.id)) }
})

import DashboardView from '../../views/DashboardView.vue'
import { resetAlertsUnread } from '../../composables/newsroom/useAlertsUnread'
import { resetBriefUnread } from '../../composables/newsroom/useBriefUnread'
import { ROUTE_NAMES } from '../../types/routes'
import { useToast } from '../../composables/useToast'

const empty = { template: '<div />' }
async function show(path = '/dashboard') {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/dashboard', name: ROUTE_NAMES.dashboard, component: DashboardView }, { path: '/agents/:tab?', name: ROUTE_NAMES.agents, component: empty }, { path: '/:rest(.*)*', component: empty }] })
  await router.push(path)
  const w = mount(DashboardView, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { w, router }
}
const tabs = (w: Awaited<ReturnType<typeof show>>['w']) => w.findAll('[data-test="board-tab"]')
const current = (w: Awaited<ReturnType<typeof show>>['w']) => tabs(w).filter((t) => t.attributes('aria-current') === 'page').map((t) => t.text())
const cardTitles = (w: Awaited<ReturnType<typeof show>>['w']) => w.findAll('[data-test="dashboard-grid"] h2').map((h) => h.text().replace(/^[\s\d-]+/, ''))

let mounted: Array<{ unmount: () => void }> = []
beforeEach(() => {
  // The unread counts are module-level pollers: start each test from none, before the mount (an afterEach reset would race the unmount).
  resetAlertsUnread()
  resetBriefUnread()
  vi.clearAllMocks()
  counts.alerts.mockResolvedValue({ unread: 0, leftOut: 0 })
  counts.latest.mockResolvedValue([])
  vi.stubGlobal('localStorage', memoryStorage())
  service.layout.mockResolvedValue({ boards: [] })
  service.save.mockImplementation(async (l: DashboardLayout) => l)
  panelsService.list.mockRejectedValue(new Error('not read')) // each test that needs the panels says what they are
  service.reset.mockResolvedValue({ boards: [] })
  stacksService.list.mockResolvedValue([
    { id: 'network', title: 'Network', purpose: '', on: 3, total: 5, stopped: 0, blocked: 0 },
    { id: 'radio', title: 'Radio', purpose: '', on: 2, total: 4, stopped: 0, blocked: 0 },
  ])
})
afterEach(() => {
  mounted.forEach((w) => w.unmount())
  mounted = []
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})
async function open(path?: string) {
  const r = await show(path)
  mounted.push(r.w)
  return r
}

describe('DashboardView', () => {
  it('opens on Home with the shipped boards, drawing only the cards it knows', async () => {
    const { w } = await open()
    expect(tabs(w).map((t) => t.text())).toEqual(['Home', 'LLM and host', 'Network', 'Radio', 'Lab', 'Automations'])
    expect(current(w)).toEqual(['Home'])
    expect(cardTitles(w).map((t) => t.toLowerCase())).toEqual(['recent conversations']) // Home ships minimal: nothing a stack board already shows
    expect(service.save).not.toHaveBeenCalled() // nothing is stored until the owner changes something
  })

  it('switches board from the tabs, and from ?board= (the stack pages link to theirs)', async () => {
    const { w, router } = await open()
    await tabs(w)[3]!.trigger('click')
    expect(current(w)).toEqual(['Radio'])
    await router.push('/dashboard?board=host')
    await flushPromises()
    expect(current(w)).toEqual(['LLM and host'])
  })

  it('shows Network as one tab with its sub-tabs under it, and moves between them without more tabs', async () => {
    const { w, router } = await open('/dashboard?board=network')
    expect(tabs(w).map((t) => t.text())).toEqual(['Home', 'LLM and host', 'Network', 'Radio', 'Lab', 'Automations'])
    expect(current(w)).toEqual(['Network'])
    const subs = () => w.findAll('[data-test="sub-tab"]')
    expect(subs().map((s) => s.text())).toEqual(['Overview', 'Devices', 'Traffic', 'Findings', 'Activity'])
    await subs()[3]!.trigger('click')
    await flushPromises()
    expect(subs().filter((s) => s.attributes('aria-current') === 'page').map((s) => s.text())).toEqual(['Findings'])
    expect(current(w)).toEqual(['Network']) // still the one tab
    await tabs(w)[0]!.trigger('click')
    expect(w.find('[data-test="sub-tabs"]').exists()).toBe(false) // the row belongs to Network only
    expect(router.currentRoute.value.path).toBe('/dashboard')
  })

  it('does not add a sub-tab of a stack that is off when its address is opened', async () => {
    stacksService.list.mockResolvedValue([{ id: 'radio', title: 'Radio', purpose: '', on: 2, total: 4, stopped: 0, blocked: 0 }])
    const { w } = await open('/dashboard?board=network-traffic')
    expect(current(w)).toEqual(['Home'])
    expect(service.save).not.toHaveBeenCalled()
  })

  it('adds a sub-tab the saved layout lacks when it is opened', async () => {
    const saved: DashboardLayout = { boards: [{ id: 'home', name: 'Home', cards: [] }, { id: 'network', name: 'Network', cards: [] }] }
    service.layout.mockResolvedValue(saved)
    const { w } = await open('/dashboard?board=network')
    expect(w.findAll('[data-test="sub-tab"]')).toHaveLength(5) // all of them are offered, present or not
    await w.findAll('[data-test="sub-tab"]')[2]!.trigger('click')
    await flushPromises()
    const last = service.save.mock.calls[service.save.mock.calls.length - 1]![0] as DashboardLayout
    expect(last.boards.map((b) => b.id)).toContain('network-traffic')
    expect(w.findAll('[data-test="sub-tab"]').filter((s) => s.attributes('aria-current') === 'page').map((s) => s.text())).toEqual(['Traffic'])
  })

  it('opens the board named in the address on arrival', async () => {
    const { w } = await open('/dashboard?board=radio')
    expect(current(w)).toEqual(['Radio'])
  })

  it('edits one card from its pencil while reading: smaller saves the layout, Done ends it', async () => {
    service.layout.mockResolvedValue({ boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }, { id: 'reminders', cols: 4, rows: 1 }] }] })
    const { w } = await open()
    await w.get('[data-test="card-host-health"] [data-test="card-edit"]').trigger('click')
    expect(w.find('[data-test="dashboard-toolbar"]').exists()).toBe(false)
    await w.get('[data-test="card-host-health"] [data-test="card-smaller"]').trigger('click')
    await flushPromises()
    expect(service.save).toHaveBeenCalledTimes(1)
    const saved = service.save.mock.calls[0]![0] as DashboardLayout
    expect(saved.boards[0]!.cards[0]).toMatchObject({ id: 'host-health', cols: 8 })
    await w.get('[data-test="card-done"]').trigger('click')
    expect(w.find('[data-test="card-controls"]').exists()).toBe(false)
  })

  it('takes a card off the board from its header, with an Undo that puts it back', async () => {
    service.layout.mockResolvedValue({ boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }, { id: 'assistant-recent', cols: 4, rows: 1 }] }] })
    const { w } = await open()
    await w.get('[data-test="arrange"]').trigger('click')
    await w.get('[data-test="card-assistant-recent"] [data-test="card-remove"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test="card-assistant-recent"]').exists()).toBe(false)
    const all = useToast().toasts.value
    const toast = all[all.length - 1]!
    expect(toast.message).toContain('was taken off this board')
    toast.action!.run()
    await flushPromises()
    expect(w.find('[data-test="card-assistant-recent"]').exists()).toBe(true)
  })

  it('adds a named tab, opens it, and puts the next card added on it', async () => {
    service.layout.mockResolvedValue({ boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }, { id: 'assistant-recent', cols: 4, rows: 1 }] }] })
    const { w } = await open()
    expect(w.find('[data-test="card-tabs"]').exists()).toBe(false) // one category needs no strip
    await w.get('[data-test="arrange"]').trigger('click')
    expect(w.find('[data-test="card-tabs"]').exists()).toBe(false) // nor does editing: Add tab is in the edit bar
    await w.get('[data-test="dashboard-toolbar"] [data-test="add-tab"]').trigger('click')
    await flushPromises()
    await w.get('[data-test="tab-name"]').setValue('Garden')
    await w.get('[data-test="add-card"]').trigger('click')
    await w.get('[data-test="catalogue-radio-around"] button').trigger('click')
    await flushPromises()
    const saved = service.save.mock.calls[service.save.mock.calls.length - 1]![0] as DashboardLayout
    expect(saved.boards[0]!.sections!.map((s) => s.name)).toEqual(['', 'Garden'])
    expect(saved.boards[0]!.cards.find((c) => c.id === 'radio-around')).toMatchObject({ section: 'section-2' })
    expect(w.findAll('[data-card-id]').map((c) => c.attributes('data-card-id'))).toEqual(['radio-around'])
  })

  // Reading shows only Edit in the head; everything that changes the board waits behind it, in one bar under the tabs.
  it('reads with only Edit in the head, and editing shows the board controls with Done', async () => {
    const { w } = await open()
    expect(w.get('[data-test="arrange"]').text()).toBe('Edit')
    for (const id of ['dashboard-toolbar', 'arrange-choices', 'spacing', 'add-card', 'add-board', 'card-controls']) expect(w.find(`[data-test="${id}"]`).exists()).toBe(false)
    await w.get('[data-test="arrange"]').trigger('click')
    expect(w.get('[data-test="arrange"]').text()).toBe('Done')
    for (const id of ['dashboard-toolbar', 'arrange-choices', 'spacing', 'add-card', 'add-board', 'card-controls']) expect(w.find(`[data-test="${id}"]`).exists()).toBe(true)
  })

  it('arranges the board in the layout of an icon, sets the spacing, and goes back to as shipped', async () => {
    const { w } = await open()
    await w.get('[data-test="arrange"]').trigger('click')
    // This test knows fewer cards than Home ships, so its Home is not the shipped one until it is put back.
    expect(w.get('[data-test="arrange-shipped"]').attributes('aria-pressed')).toBe('false')
    await w.get('[data-test="arrange-one"]').trigger('click')
    expect((saved(0) as DashboardLayout).boards[0]!.cards.every((c) => c.cols === 12)).toBe(true)
    expect(w.get('[data-test="arrange-one"]').attributes('aria-pressed')).toBe('true')
    await w.get('[data-test="arrange-two-over-one"]').trigger('click')
    // One card fills the first row only, so the board comes out as two columns, and that (the earlier) choice is the one shown pressed.
    expect((saved(1) as DashboardLayout).boards[0]!.cards.every((c) => c.cols === 6)).toBe(true)
    expect(w.get('[data-test="arrange-two"]').attributes('aria-pressed')).toBe('true')
    await w.get('[data-test="spacing"]').findAll('button').find((b) => b.text() === 'Roomy')!.trigger('click')
    expect(w.get('[data-test="dashboard-grid"]').attributes('data-spacing')).toBe('roomy')
    await w.get('[data-test="arrange-shipped"]').trigger('click')
    expect(w.get('[data-test="arrange-shipped"]').attributes('aria-pressed')).toBe('true')
  })

  it('adds a blank board and opens it', async () => {
    const { w } = await open()
    await w.get('[data-test="arrange"]').trigger('click')
    await w.get('[data-test="add-board"]').trigger('click')
    await w.get('[data-test="add-blank-board"]').trigger('click')
    await flushPromises()
    expect(current(w)).toEqual(['New board'])
    expect(w.get('[data-test="empty-tab"]').text()).toContain('Press Add card')
  })

  it('adds a card from the catalogue to the open board', async () => {
    const { w } = await open('/dashboard?board=automations')
    await w.get('[data-test="arrange"]').trigger('click')
    await w.get('[data-test="add-card"]').trigger('click')
    await w.get('[data-test="catalogue-radio-around"] button').trigger('click')
    await flushPromises()
    expect(cardTitles(w).map((t) => t.toLowerCase())).toContain('around you')
    await w.get('[data-test="add-card"]').trigger('click')
    expect(w.get('[data-test="catalogue-radio-around"]').text()).toContain('On this board') // it closes after an add; opened again it says so
  })

  it('offers only the cards and boards of a stack that has a module on', async () => {
    stacksService.list.mockResolvedValue([{ id: 'network', title: 'Network', purpose: '', on: 3, total: 5, stopped: 0, blocked: 0 }, { id: 'radio', title: 'Radio', purpose: '', on: 0, total: 4, stopped: 0, blocked: 0 }, { id: 'reminders', title: 'Reminders', purpose: '', on: 1, total: 1, stopped: 0, blocked: 0 }])
    const { w } = await open('/dashboard?board=automations')
    await w.get('[data-test="arrange"]').trigger('click')
    await w.get('[data-test="add-card"]').trigger('click')
    expect(w.find('[data-test="catalogue-reminders"]').exists()).toBe(true) // the reminders stack is on
    expect(w.find('[data-test="catalogue-radio-around"]').exists()).toBe(false) // the radio stack has nothing on
    await w.get('[data-test="add-board"]').trigger('click')
    expect(w.find('[data-test="add-board-network"]').exists()).toBe(false) // already on the dashboard, so not offered again
    expect(w.find('[data-test="add-board-radio"]').exists()).toBe(false) // and Radio has nothing on
  })

  it('hides the Reminders card while the Reminders stack is off', async () => {
    stacksService.list.mockResolvedValue([{ id: 'reminders', title: 'Reminders', purpose: '', on: 0, total: 1, stopped: 0, blocked: 0 }])
    const { w } = await open('/dashboard?board=automations')
    await w.get('[data-test="arrange"]').trigger('click')
    await w.get('[data-test="add-card"]').trigger('click')
    expect(w.find('[data-test="catalogue-reminders"]').exists()).toBe(false)
  })

  it('hides the board and the cards of a stack that has nothing on, and shows them again when it is back on', async () => {
    stacksService.list.mockResolvedValue([{ id: 'network', title: 'Network', purpose: '', on: 3, total: 5, stopped: 0, blocked: 0 }, { id: 'radio', title: 'Radio', purpose: '', on: 0, total: 4, stopped: 0, blocked: 0 }])
    const { w } = await open()
    expect(tabs(w).map((t) => t.text())).toEqual(['Home', 'LLM and host', 'Network', 'Lab', 'Automations'])
    expect(cardTitles(w).map((t) => t.toLowerCase())).toEqual(['recent conversations'])
    expect(service.save).not.toHaveBeenCalled() // hidden, not deleted
  })

  it('says a shipped board has cards it was saved without, adds them on request and does not ask again', async () => {
    service.layout.mockResolvedValue({ boards: [
      { id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }] },
      { id: 'radio', name: 'Radio', cards: [{ id: 'host-health', cols: 12, rows: 1 }] },
    ] })
    const { w } = await open('/dashboard?board=radio')
    expect(w.text()).toContain('New on this board: Around you.')
    await w.get('[data-test="add-new-cards"]').trigger('click')
    await flushPromises()
    expect(cardTitles(w).map((t) => t.toLowerCase())).toContain('around you')
    expect(w.find('[data-test="add-new-cards"]').exists()).toBe(false)
  })

  it('stops offering new cards once they were declined', async () => {
    service.layout.mockResolvedValue({ boards: [
      { id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }] },
      { id: 'radio', name: 'Radio', cards: [{ id: 'host-health', cols: 12, rows: 1 }] },
    ] })
    const { w } = await open('/dashboard?board=radio')
    await w.get('[data-test="dismiss-new-cards"]').trigger('click')
    expect(w.find('[data-test="add-new-cards"]').exists()).toBe(false)
    expect(cardTitles(w).map((t) => t.toLowerCase())).not.toContain('around you')
    expect(service.save).not.toHaveBeenCalled()
  })

  it('puts every board back as shipped from the Add board menu, after asking', async () => {
    service.layout.mockResolvedValue({ boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }] }] })
    const { w } = await open()
    await w.get('[data-test="arrange"]').trigger('click')
    await w.get('[data-test="add-board"]').trigger('click')
    await w.get('[data-test="reset-all-boards"]').trigger('click')
    await flushPromises()
    expect(service.reset).not.toHaveBeenCalled() // the dialog asks first
    const { useConfirm } = await import('../../composables/ui/useConfirm')
    useConfirm().handleConfirm()
    await flushPromises()
    expect(service.reset).toHaveBeenCalledTimes(1)
  })

  it('says a linked card is not on the saved board, and adds it with one press', async () => {
    service.layout.mockResolvedValue({ boards: [
      { id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }] },
      { id: 'radio', name: 'Radio', cards: [{ id: 'host-health', cols: 12, rows: 1 }] },
    ] })
    const { w } = await open('/dashboard?board=radio&card=radio-around')
    expect(w.get('[data-test="add-wanted-card"]').text()).toBe('Add it')
    expect(w.text()).toContain('Around you is not on this board.')
    await w.get('[data-test="add-wanted-card"]').trigger('click')
    await flushPromises()
    expect(cardTitles(w).map((t) => t.toLowerCase())).toContain('around you')
    expect(w.find('[data-test="add-wanted-card"]').exists()).toBe(false)
  })

  it('adds a shipped board that a saved layout predates when a stack page links to it', async () => {
    service.layout.mockResolvedValue({ boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }] }] })
    stacksService.list.mockResolvedValue([{ id: 'agents', title: 'Agents', purpose: '', on: 2, total: 2, stopped: 0, blocked: 0 }])
    const { w } = await open('/dashboard?board=agents')
    expect(current(w)).toEqual(['Agents'])
    expect(service.save).toHaveBeenCalledTimes(1)
  })

  it('does not make up a board that did not ship', async () => {
    service.layout.mockResolvedValue({ boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }] }] })
    const { w } = await open('/dashboard?board=nothing-like-this')
    expect(current(w)).toEqual(['Home'])
    expect(service.save).not.toHaveBeenCalled()
  })

  it('says nothing when the linked card is already on the board', async () => {
    const { w } = await open('/dashboard?board=host&card=host-health')
    expect(w.find('[data-test="add-wanted-card"]').exists()).toBe(false)
  })

  it('offers everything when the list of stacks cannot be read', async () => {
    stacksService.list.mockRejectedValue(new Error('down'))
    const { w } = await open('/dashboard?board=automations')
    await w.get('[data-test="arrange"]').trigger('click')
    await w.get('[data-test="add-card"]').trigger('click')
    expect(w.find('[data-test="catalogue-radio-around"]').exists()).toBe(true)
  })

  it('says why it shows the standard boards when the layout cannot be read', async () => {
    service.layout.mockRejectedValue(new Error('the server is down'))
    const { w } = await open()
    expect(w.get('[data-test="dashboard-error"]').text()).toBe('the server is down')
    expect(tabs(w)).toHaveLength(6)
  })

  describe('the Newsroom tab (ADR-0089)', () => {
    const withNewsroom = () => stacksService.list.mockResolvedValue([{ id: 'newsroom', title: 'Newsroom', purpose: '', on: 2, total: 3, stopped: 0, blocked: 0 }])

    it('is one tab with Brief and Feed, each a page in place of cards', async () => {
      withNewsroom()
      const { w } = await open('/dashboard?board=newsroom')
      expect(current(w)).toEqual(['Newsroom'])
      expect(w.findAll('[data-test="sub-tab"]').map((s) => s.text())).toEqual(['Brief', 'Feed'])
      expect(w.get('[data-test="fake-view"]').text()).toBe('the brief')
      expect(w.find('[data-test="dashboard-grid"]').exists()).toBe(false)
      await w.findAll('[data-test="sub-tab"]')[1]!.trigger('click')
      await flushPromises()
      expect(w.get('[data-test="fake-view"]').text()).toBe('the feed')
      expect(w.get('[data-test="board-view-newsroom-feed"]').classes()).toContain('max-w-[1072px]')
    })

    it('leaves the card controls out of the edit bar on a page board, and keeps adding a board', async () => {
      withNewsroom()
      const { w } = await open('/dashboard?board=newsroom')
      await w.get('[data-test="arrange"]').trigger('click')
      expect(w.find('[data-test="dashboard-toolbar"]').exists()).toBe(true)
      expect(w.find('[data-test="add-card"]').exists()).toBe(false)
      expect(w.find('[data-test="arrange-choices"]').exists()).toBe(false)
      expect(w.find('[data-test="spacing"]').exists()).toBe(false)
    })

    it('dots Brief while a brief waits unread and Feed while alerts do, and the Newsroom tab says both', async () => {
      withNewsroom()
      counts.latest.mockResolvedValue([{ edition_id: 1, name: 'Morning', issue_id: 4, made_at: '2026-11-24T06:00:00Z', read: false }])
      counts.alerts.mockResolvedValue({ unread: 3, leftOut: 0 })
      const { w } = await open('/dashboard?board=newsroom')
      const subs = w.findAll('[data-test="sub-tab"]')
      expect(subs.map((s) => s.find('[data-test="sub-tab-dot"]').exists())).toEqual([true, true])
      expect(subs[1]!.text()).toContain('3 unread alerts')
      const tab = tabs(w).find((t) => t.text().startsWith('Newsroom'))!
      expect(tab.find('[data-test="board-tab-dot"]').exists()).toBe(true)
      expect(tab.text()).toMatch(/brief.*3 unread alerts/i)
    })
  })
  describe('the cards of panels that are gone', () => {
    const board = { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }, { id: 'panel-gone', cols: 4, rows: 1 }, { id: 'panel-kept', cols: 4, rows: 1 }] }] }
    const saved = () => service.save.mock.calls.map((c) => (c[0] as DashboardLayout).boards[0]!.cards.map((k) => k.id))

    it('are taken off the boards once the panels have been read, and the others stay', async () => {
      service.layout.mockResolvedValue(board)
      panelsService.list.mockResolvedValue({ enabled: true, panels: [{ id: 'kept', title: 'Kept', pieces: [] }], tools: [] })
      await open()
      expect(saved()[saved().length - 1]).toEqual(['host-health', 'panel-kept'])
    })

    it('go in one saved edit, however many there are', async () => {
      service.layout.mockResolvedValue({ boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }, { id: 'panel-a', cols: 4, rows: 1 }, { id: 'panel-b', cols: 4, rows: 1 }] }] })
      panelsService.list.mockResolvedValue({ enabled: true, panels: [], tools: [] })
      await open()
      expect(saved()).toEqual([['host-health']])
    })

    it('stay when the panels could not be read: an unread list says nothing about which panels are gone', async () => {
      service.layout.mockResolvedValue(board)
      await open()
      expect(service.save).not.toHaveBeenCalled()
    })
  })

})

function saved(call: number) {
  return service.save.mock.calls[call]![0]
}
