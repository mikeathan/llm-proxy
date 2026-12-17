import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import AgentSources from '../../../components/agents/AgentSources.vue'
import { useAskPanel } from '../../../composables/ui/useAskPanel'
import { useLastWorkspace } from '../../../composables/ui/useLastWorkspace'
import { ROUTE_NAMES } from '../../../types/routes'
import { memoryStorage } from '../../helpers/memoryStorage'

const service = vi.hoisted(() => ({ list: vi.fn(), test: vi.fn(), add: vi.fn(), update: vi.fn(), remove: vi.fn(), discover: vi.fn() }))
const net = vi.hoisted(() => ({ devices: vi.fn(async () => { throw new Error('the Network stack is off') }), nearby: vi.fn(async () => { throw new Error('the Network stack is off') }), nearbyLook: vi.fn() }))
vi.mock('../../../services/netaudit/netauditService', () => ({ NetauditService: net }))
vi.mock('../../../services/agents/sourcesService', () => ({ SourcesService: service }))
const ledger = vi.hoisted(() => ({ list: vi.fn(), undo: vi.fn() }))
vi.mock('../../../services/agents/housekeepingService', () => ({
  ChangesService: ledger,
  IdleService: { list: vi.fn(async () => ({ items: [], idle_after_days: 30 })), keep: vi.fn() },
  WatchesService: { list: vi.fn(async () => ({ enabled: true, watches: [], channels: [], max: 20 })), add: vi.fn(), remove: vi.fn() },
}))
const confirmMock = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm: confirmMock }) }))
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn(), undoable: vi.fn() }
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

const source = (name: string) => ({
  name, url: `https://${name}.example/Items`, host: `${name}.example`, enabled: true, auth_kind: 'none', has_secret: false, tool: `source__${name}`,
  reads: [{ name: 'movies', path: '/m', about: '', method: 'GET' as const, body: '', fields: [] }],
})

import { fakeMatchMedia } from '../../helpers/fakeMatchMedia'

async function mountAt(query: string) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/agents/:tab?', name: ROUTE_NAMES.agents, component: { template: '<div />' } }] })
  await router.push('/agents/tools?section=sources' + query)
  await router.isReady()
  const w = mount(AgentSources, { global: { plugins: [router], stubs: { Icon: true } } })
  await flushPromises()
  return { w, router }
}

// The viewport: a phone by default (it starts on the list); `viewport(true)` is a desktop, where the first source opens beside the list.
const viewport = (desktop: boolean) => vi.stubGlobal('matchMedia', fakeMatchMedia(desktop ? 1440 : 390).matchMedia)

// Each page listens to the shared refresh signal: one left mounted from an earlier test would read the list too.
enableAutoUnmount(afterEach)

describe('AgentSources', () => {
  beforeEach(() => {
    viewport(false)
    vi.clearAllMocks()
    vi.stubGlobal('localStorage', memoryStorage())
    useLastWorkspace().remember('workspace-1')
    useAskPanel().hide()
    useAskPanel().pending.value = ''
    service.list.mockResolvedValue({ enabled: true, sources: [source('jellyfin'), source('pihole')] })
    ledger.list.mockResolvedValue({ changes: [] })
  })

  it('lists every source as one line and opens the chosen one beside the list', async () => {
    const { w } = await mountAt('&source=pihole')
    expect(w.findAll('[data-test="source-rail-item"]').map((r) => r.text())).toEqual([expect.stringContaining('jellyfin'), expect.stringContaining('pihole')])
    expect(w.findAll('[data-test="source-form"]')).toHaveLength(1)
    expect(w.get('[data-test="source-form"] h3').text()).toBe('pihole')
  })

  it('opens the first source beside the list on a desktop, unless the address names one', async () => {
    viewport(true)
    const first = await mountAt('')
    expect(first.router.currentRoute.value.query.source).toBe('jellyfin')
    expect(first.w.get('[data-test="source-form"] h3').text()).toBe('jellyfin')
    expect(first.w.find('[data-test="source-pick"]').exists()).toBe(false)
    const named = await mountAt('&source=pihole')
    expect(named.w.get('[data-test="source-form"] h3').text()).toBe('pihole')
  })

  it('opens the first source when a new one is given up, on a desktop, and never pulls the owner back after they navigate away', async () => {
    viewport(true)
    const { w, router } = await mountAt('&source=new')
    await w.get('[data-test="source-chooser-cancel"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.source).toBe('jellyfin')
    await router.push('/agents/tools?section=mcp')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ section: 'mcp' })
  })

  it('opens the first source on a desktop when the address names one that is gone', async () => {
    viewport(true)
    const { router } = await mountAt('&source=gone')
    expect(router.currentRoute.value.query.source).toBe('jellyfin')
  })

  it('asks the owner to choose when none is open, and offers a filter only for a long list', async () => {
    const { w } = await mountAt('')
    expect(w.find('[data-test="source-form"]').exists()).toBe(false)
    expect(w.find('[data-test="source-pick"]').exists()).toBe(true)
    expect(w.find('input[type="search"]').exists()).toBe(false)
    service.list.mockResolvedValue({ enabled: true, sources: Array.from({ length: 9 }, (_, i) => source('s' + i)) })
    const long = await mountAt('')
    expect(long.w.find('input[type="search"]').exists()).toBe(true)
    await long.w.get('input[type="search"]').setValue('s3')
    expect(long.w.findAll('[data-test="source-rail-item"]')).toHaveLength(1)
  })

  it('saves a change with a notice that undoes exactly that change', async () => {
    let at = 'T1'
    ledger.list.mockImplementation(async () => ({ changes: [{ at, kind: 'source', name: 'pihole', action: 'changed', undoable: true }] }))
    service.update.mockImplementation(async () => { at = 'T2' })
    ledger.undo.mockResolvedValue({ undone: 'The source "pihole" was put back as it was.' })
    const { w } = await mountAt('&source=pihole')
    await w.get('[data-test="source-about"]').setValue('The DNS filter')
    await w.get('[data-test="source-form"]').trigger('submit')
    await flushPromises()
    expect(toast.undoable).toHaveBeenCalledWith('pihole is saved', expect.any(Function))
    await toast.undoable.mock.calls[0]![1]()
    await flushPromises()
    expect(ledger.undo).toHaveBeenCalledWith(expect.objectContaining({ at: 'T2', kind: 'source', name: 'pihole' }))
  })

  it('opens a new source on an address from the Network page and looks for its endpoints at once; a hostile address opens the choice', async () => {
    service.discover.mockResolvedValue({ ok: false, problem: 'nothing' })
    const { w } = await mountAt('&source=new&base=' + encodeURIComponent('http://192.168.50.20:8080'))
    expect((w.get('[data-test="source-url"]').element as HTMLInputElement).value).toBe('http://192.168.50.20:8080')
    expect((w.get('[data-test="source-name"]').element as HTMLInputElement).value).toBe('d-192-168-50-20')
    expect(service.discover).toHaveBeenCalledWith(expect.objectContaining({ url: 'http://192.168.50.20:8080' }))
    const bad = await mountAt('&source=new&base=' + encodeURIComponent('javascript:alert(1)'))
    expect(bad.w.find('[data-test="source-presets"]').exists()).toBe(true)
    expect(service.discover).toHaveBeenCalledTimes(1)
  })

  it('adds a new source without asking about unsaved changes, and ends on its own address', async () => {
    service.add.mockResolvedValue(undefined)
    const { w, router } = await mountAt('&source=new')
    await w.get('[data-test="source-any"]').trigger('click')
    await w.get('[data-test="source-name"]').setValue('plex')
    await w.get('[data-test="source-url"]').setValue('http://plex.example')
    await w.get('[data-test="source-read-add"]').trigger('click')
    await w.get('[data-test="source-read-name"]').setValue('library')
    await w.get('[data-test="source-read-path"]').setValue('/library')
    await w.get('[data-test="source-form"]').trigger('submit')
    await flushPromises()
    expect(service.add).toHaveBeenCalledTimes(1)
    expect(confirmMock).not.toHaveBeenCalled()
    expect(router.currentRoute.value.query.source).toBe('plex')
  })

  it('asks before removing a source, because its key goes with it, then offers Undo', async () => {
    let removed = false
    ledger.list.mockImplementation(async () => ({ changes: removed ? [{ at: 'T9', kind: 'source', name: 'pihole', action: 'removed', undoable: true }] : [] }))
    service.remove.mockImplementation(async () => { removed = true })
    confirmMock.mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    const { w } = await mountAt('&source=pihole')
    await w.get('[data-test="source-remove"]').trigger('click')
    await flushPromises()
    expect(service.remove).not.toHaveBeenCalled()
    await w.get('[data-test="source-remove"]').trigger('click')
    await flushPromises()
    expect(service.remove).toHaveBeenCalledWith('pihole')
    expect(toast.undoable).toHaveBeenCalledWith('pihole is removed', expect.any(Function))
  })

  it('lists a removed source under the list with Restore', async () => {
    ledger.list.mockResolvedValue({ changes: [{ at: 'T9', kind: 'source', name: 'old', action: 'removed', undoable: true }] })
    ledger.undo.mockResolvedValue({ undone: 'The source "old" was added back.', note: 'Type the sign-in value again: a key is never kept in the ledger.' })
    const { w } = await mountAt('')
    expect(w.get('[data-test="removed-row"]').text()).toContain('old')
    await w.get('[data-test="removed-restore"]').trigger('click')
    await flushPromises()
    expect(ledger.undo).toHaveBeenCalledWith(expect.objectContaining({ at: 'T9', name: 'old' }))
    expect(toast.info).toHaveBeenCalledWith(expect.stringContaining('Type the sign-in value again'))
  })

  describe('Fix with the assistant', () => {
    const testRead = async (answer: { ok: boolean; problem?: string }) => {
      service.test.mockResolvedValue(answer)
      const { w } = await mountAt('&source=jellyfin')
      await w.get('[data-test="source-read-test"]').trigger('click')
      await flushPromises()
      return w
    }

    it('is not shown for a source that was not tested or whose test passed', async () => {
      const { w } = await mountAt('&source=jellyfin')
      expect(w.find('[data-test="source-fix"]').exists()).toBe(false)
      expect((await testRead({ ok: true })).find('[data-test="source-fix"]').exists()).toBe(false)
    })

    it('appears after a failed test and puts the source and read in the assistant, without the problem text', async () => {
      const w = await testRead({ ok: false, problem: 'HTTP 401 for secret-token' })
      await w.get('[data-test="source-fix"]').trigger('click')
      const { open, pending } = useAskPanel()
      expect(open.value).toBe(true)
      expect(pending.value).toBe('My "jellyfin" HTTP source, read "movies" failed its test. Check what is saved and fix it.')
      expect(pending.value).not.toContain('401')
    })

    it('is not offered when no workspace is known to ask in', async () => {
      useLastWorkspace().forget('workspace-1')
      expect((await testRead({ ok: false, problem: 'x' })).find('[data-test="source-fix"]').exists()).toBe(false)
    })
  })

  describe('tests, reloads and the rail (sources review 2026-12-17)', () => {
    const readState = (w: Awaited<ReturnType<typeof mountAt>>['w']) => w.get('[data-test="source-read-tab"]').attributes('data-state')

    it('drops a test answer that comes back after another source was opened', async () => {
      let answer!: (v: unknown) => void
      service.test.mockImplementationOnce(() => new Promise((r) => { answer = r }))
      const { w, router } = await mountAt('&source=jellyfin')
      await w.get('[data-test="source-read-test"]').trigger('click')
      await router.push('/agents/tools?section=sources&source=pihole')
      await flushPromises()
      answer({ ok: true, read: 'movies', size: 10 })
      await flushPromises()
      expect(w.get('[data-test="source-form"] h3').text()).toBe('pihole')
      expect(readState(w)).toBe('untested')
      expect(w.get('[data-test="source-read-test"]').attributes('disabled')).toBeUndefined()
    })

    it('stops Test all when another source is opened', async () => {
      const two = { ...source('jellyfin'), reads: [...source('jellyfin').reads, { name: 'series', path: '/s', about: '', method: 'GET' as const, body: '', fields: [] }] }
      service.list.mockResolvedValue({ enabled: true, sources: [two, source('pihole')] })
      let answer!: (v: unknown) => void
      service.test.mockImplementationOnce(() => new Promise((r) => { answer = r })).mockResolvedValue({ ok: true, size: 1 })
      const { w, router } = await mountAt('&source=jellyfin')
      await w.get('[data-test="source-test-all"]').trigger('click')
      await router.push('/agents/tools?section=sources&source=pihole')
      await flushPromises()
      answer({ ok: true, read: 'movies', size: 10 })
      await flushPromises()
      expect(service.test).toHaveBeenCalledTimes(1)
    })

    it('keeps the test results when the source is turned off and on', async () => {
      // A new list on every read, as the server sends: the page follows it.
      service.list.mockImplementation(async () => ({ enabled: true, sources: [source('jellyfin'), source('pihole')] }))
      service.test.mockResolvedValue({ ok: true, read: 'movies', size: 10 })
      service.update.mockResolvedValue(undefined)
      const { w } = await mountAt('&source=jellyfin')
      await w.get('[data-test="source-read-test"]').trigger('click')
      await flushPromises()
      expect(readState(w)).toBe('ok')
      await w.get('[data-test="source-toggle"]').trigger('click')
      await flushPromises()
      expect(service.update).toHaveBeenCalledWith(expect.objectContaining({ name: 'jellyfin', enabled: false }))
      expect(service.list.mock.calls.length).toBeGreaterThan(1)
      expect(readState(w)).toBe('ok')
    })

    it('reads the list once after a change, not twice', async () => {
      service.update.mockResolvedValue(undefined)
      const { w } = await mountAt('&source=jellyfin')
      service.list.mockClear()
      await w.get('[data-test="source-toggle"]').trigger('click')
      await flushPromises()
      expect(service.list).toHaveBeenCalledTimes(1)
    })

    it('keeps the list on screen when a later read of it fails, and says so in a notice', async () => {
      service.update.mockResolvedValue(undefined)
      const { w } = await mountAt('&source=jellyfin')
      service.list.mockRejectedValueOnce(new Error('the server is restarting'))
      await w.get('[data-test="source-toggle"]').trigger('click')
      await flushPromises()
      expect(w.findAll('[data-test="source-rail-item"]')).toHaveLength(2)
      expect(toast.error).toHaveBeenCalledWith(expect.stringContaining('the server is restarting'))
    })

    it('says a failed remove once, in a notice, and not again in the form', async () => {
      confirmMock.mockResolvedValue(true)
      service.remove.mockRejectedValue(new Error('locked'))
      const { w } = await mountAt('&source=jellyfin')
      await w.get('[data-test="source-remove"]').trigger('click')
      await flushPromises()
      expect(toast.error).toHaveBeenCalledWith(expect.stringContaining('locked'))
      expect(w.find('[data-test="source-form-error"]').exists()).toBe(false)
    })

    it('marks a source in the rail whose read failed its test, or whose read the service moved', async () => {
      service.list.mockResolvedValue({ enabled: true, sources: [source('jellyfin'), { ...source('pihole'), moved: ['movies'] }] })
      service.test.mockResolvedValue({ ok: false, read: 'movies', problem: 'refused' })
      const { w } = await mountAt('&source=jellyfin')
      const states = () => w.findAll('[data-test="source-rail-item"]').map((r) => r.attributes('data-state'))
      expect(states()).toEqual(['on', 'look'])
      await w.get('[data-test="source-read-test"]').trigger('click')
      await flushPromises()
      expect(states()).toEqual(['failing', 'look'])
      expect(w.get('[data-test="source-rail"]').attributes('aria-label')).toBe('Sources')
    })
  })
})
