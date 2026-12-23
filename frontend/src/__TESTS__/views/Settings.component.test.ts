import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import { createMemoryHistory, RouterView } from 'vue-router'
import { createAppRouter } from '../../router'
import { AdminApiService } from '../../services/admin/adminService'
import { DEFAULT_CONFIG, useConfig } from '../../composables/models/useConfig'
import type { GlobalConfig } from '../../types/admin'

vi.mock('../../services/admin/adminService', () => ({
  AdminApiService: {
    fetchState: vi.fn(),
    updateConfig: vi.fn(),
    fetchProviderManifests: vi.fn(),
    fetchProviderKeys: vi.fn(),
    saveProviderKeys: vi.fn(),
    deleteAllProviderKeys: vi.fn(),
    testConnection: vi.fn(),
    restartSystem: vi.fn(),
    probeHealth: vi.fn(),
  },
}))

const models = { state: ref(null), availableModels: ref([]), refresh: vi.fn() }
vi.mock('../../composables/models/useModels', () => ({ useModels: () => models }))
const logLevel = { logLevel: ref('info'), updateLogLevel: vi.fn(), saveLogLevel: vi.fn() }
vi.mock('../../composables/system/useMetrics', () => ({ useLogLevel: () => logLevel }))
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn(), show: vi.fn() }
vi.mock('../../composables/useToast', () => ({ useToast: () => toast }))
const confirm = vi.fn()
vi.mock('../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
// The viewport: wide unless a test sets 'base' (a phone).
const layout = { breakpoint: ref<string>('lg'), isMobile: ref(false) }
vi.mock('../../composables/ui/useResponsiveLayout', () => ({ useResponsiveLayout: () => layout }))

import { fieldByLabel } from '../helpers/fieldByLabel'

// Sections with their own data layers are characterised in their own tests.
const STUBS = {
  Icon: true,
  BrandMark: true,
  SecuritySettings: true,
  CommunicationSettings: true,
  SearchSettings: true,
  GuardrailSettings: true,
  AppearanceSettings: true,
  AgentsSettings: true,
}

const LOADED: GlobalConfig = { ...structuredClone(DEFAULT_CONFIG), primary_model: 'qwen', workspaces_dir: '/srv/ws' }

// Through a RouterView, as the app renders it, so route guards take part.
async function mountSettings(path = '/settings/storage') {
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  const w = mount(defineComponent({ render: () => h(RouterView) }), { global: { plugins: [router], stubs: STUBS }, attachTo: document.body })
  await vi.waitFor(() => expect(w.find('h1').exists()).toBe(true))
  await flushPromises()
  return { w, router }
}

type Mounted = Awaited<ReturnType<typeof mountSettings>>['w']
const buttonByText = (w: Mounted, text: RegExp) => w.findAll('button').find((b) => text.test(b.text()))!
const workspacesDir = (w: Mounted) => fieldByLabel(w, /workspaces directory/i)

// Characterised against Settings.vue first (plan D22), then moved to the
// redesigned page: the same loads, saves and targets, plus the save model.
describe('Settings (global)', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useConfig().config.value = structuredClone(DEFAULT_CONFIG)
    vi.mocked(AdminApiService.fetchState).mockResolvedValue({ config: structuredClone(LOADED) } as never)
    vi.mocked(AdminApiService.fetchProviderManifests).mockResolvedValue([])
    vi.mocked(AdminApiService.fetchProviderKeys).mockResolvedValue([])
    vi.mocked(AdminApiService.updateConfig).mockResolvedValue()
    vi.mocked(AdminApiService.restartSystem).mockResolvedValue()
    vi.mocked(AdminApiService.probeHealth).mockResolvedValue(false)
    confirm.mockResolvedValue(true)
    layout.breakpoint.value = 'lg'
    logLevel.logLevel.value = 'info'
  })
  afterEach(() => {
    document.body.innerHTML = ''
  })

  // The log level is part of the page's one save model: choosing a level is an unsaved edit, Save sends it, Discard drops it.
  it('saves the log level with the other settings, never on the spot', async () => {
    const { w } = await mountSettings()
    await w.findAll('button').find((b) => /^debug$/i.test(b.text()))!.trigger('click')
    expect(logLevel.saveLogLevel).not.toHaveBeenCalled()
    expect(w.text()).toContain('Unsaved changes')
    await buttonByText(w, /^save settings$/i).trigger('click')
    await flushPromises()
    expect(logLevel.saveLogLevel).toHaveBeenCalledWith('DEBUG')
    expect(AdminApiService.updateConfig).not.toHaveBeenCalled() // only the level changed
  })

  it('builds a section on its first visit and keeps it, with its unsaved edit, after that', async () => {
    const { w, router } = await mountSettings()
    expect(w.find('search-settings-stub').exists()).toBe(false)
    await workspacesDir(w).setValue('/srv/elsewhere')
    await router.push('/settings/search')
    await flushPromises()
    expect(w.find('search-settings-stub').exists()).toBe(true)
    await router.push('/settings/storage')
    await flushPromises()
    expect((workspacesDir(w).element as HTMLInputElement).value).toBe('/srv/elsewhere')
    expect(w.find('search-settings-stub').exists()).toBe(true)
  })

  it('drops a chosen log level on Discard', async () => {
    const { w } = await mountSettings()
    await w.findAll('button').find((b) => /^debug$/i.test(b.text()))!.trigger('click')
    await buttonByText(w, /discard changes/i).trigger('click')
    await flushPromises()
    expect(w.text()).not.toContain('Unsaved changes')
    expect(logLevel.saveLogLevel).not.toHaveBeenCalled()
  })

  describe('on a phone', () => {
    beforeEach(() => {
      layout.breakpoint.value = 'base'
    })

    it('opens on the list of sections, with no tabs', async () => {
      const { w } = await mountSettings('/settings')
      expect(w.find('[data-test="settings-menu"]').exists()).toBe(true)
      expect(w.find('.settings-tab').exists()).toBe(false)
      expect(w.find('[data-test="settings-back"]').exists()).toBe(false)
      expect(w.find('h1').text()).toBe('Settings')
    })

    it('opens a section as its own page with a way back', async () => {
      const { w, router } = await mountSettings('/settings')
      await w.get('[data-test="settings-menu-storage"]').trigger('click')
      await flushPromises()
      expect(router.currentRoute.value.fullPath).toBe('/settings/storage')
      expect(w.find('[data-test="settings-menu"]').exists()).toBe(false)
      expect(w.find('h1').text()).toBe('Storage & logging')
      expect(w.find('.settings-tab').exists()).toBe(false)
      await w.get('[data-test="settings-back"]').trigger('click')
      await flushPromises()
      expect(router.currentRoute.value.fullPath).toBe('/settings')
    })

    it('keeps an edit while moving back to the list', async () => {
      const { w } = await mountSettings('/settings/storage')
      await workspacesDir(w).setValue('/data/ws')
      await w.get('[data-test="settings-back"]').trigger('click')
      await flushPromises()
      expect(w.text()).toContain('Unsaved changes')
    })
  })

  it('loads the configuration on mount', async () => {
    const { w } = await mountSettings()
    expect(AdminApiService.fetchState).toHaveBeenCalledTimes(1)
    expect((workspacesDir(w).element as HTMLInputElement).value).toBe('/srv/ws')
  })

  it('shows the four tabs, marks the current one, and lists the sections of a group', async () => {
    const { w } = await mountSettings('/settings/search')
    const tabs = w.get('nav[aria-label="Settings"]')
    expect(tabs.findAll('a').map((a) => a.text())).toEqual(['General', 'Safety', 'Connectors', 'Appearance'])
    expect(tabs.findAll('a[aria-current="page"]').map((a) => a.text())).toEqual(['Connectors'])
    const sections = w.get('nav[aria-label="Connectors sections"]')
    expect(sections.findAll('a').map((a) => a.attributes('href'))).toEqual(['/settings/communication', '/settings/search', '/settings/weather'])
    expect(sections.findAll('a[aria-current="page"]').map((a) => a.attributes('href'))).toEqual(['/settings/search'])
  })

  it('splits General into short sections, each its own page', async () => {
    const { w } = await mountSettings('/settings/memory')
    const row = w.get('nav[aria-label="General sections"]')
    expect(row.findAll('a').map((a) => a.text())).toEqual(['Agents', 'Memory, reminders & attention', 'Storage & logging', 'Stacks'])
    expect(row.get('a[aria-current="page"]').attributes('href')).toBe('/settings/memory')
    const visible = w.findAll('section').filter((p) => p.isVisible()).map((p) => p.text())
    expect(visible.some((t) => /reminders/i.test(t))).toBe(true)
    expect(visible.some((t) => /workspace storage/i.test(t))).toBe(false)
  })

  it('keeps every section reachable from the tabs, and nothing about models', async () => {
    const { w } = await mountSettings('/settings/memory')
    const hrefs = w.findAll('nav a').map((a) => a.attributes('href'))
    expect(hrefs).toEqual(expect.arrayContaining(['/settings/agents', '/settings/memory', '/settings/storage', '/settings/security', '/settings/communication', '/settings/appearance']))
    for (const moved of ['/settings/local', '/settings/runs', '/settings/local-models', '/settings/processes', '/settings/openai']) expect(hrefs).not.toContain(moved)
  })

  // Everything about models moved to the Models page (Constitution III.8 as amended 2026-11-26); an old link lands on the tab that holds it.
  it.each([
    ['/settings/local-models', '/models'],
    ['/settings/local', '/models/engine'],
    ['/settings/processes', '/models/engine'],
    ['/settings/runs', '/models/routing'],
    ['/settings/openai', '/models/providers/openai'],
    ['/settings/nvidia', '/models/providers/nvidia'],
  ])('sends %s to %s', async (from, to) => {
    const router = createAppRouter(createMemoryHistory())
    await router.push(from)
    expect(router.currentRoute.value.fullPath).toBe(to)
  })

  it('offers Save only once something changed, then saves the whole configuration', async () => {
    const { w } = await mountSettings()
    expect(w.findAll('button').some((b) => /^save settings$/i.test(b.text()))).toBe(false)
    await workspacesDir(w).setValue('/data/ws')
    expect(w.text()).toContain('Unsaved changes')
    await buttonByText(w, /^save settings$/i).trigger('click')
    await flushPromises()
    expect(AdminApiService.updateConfig).toHaveBeenCalledWith(expect.objectContaining({ primary_model: 'qwen', workspaces_dir: '/data/ws' }))
    expect(toast.success).toHaveBeenCalled()
    expect(w.text()).not.toContain('Unsaved changes')
  })

  it('shows a failed save next to Save and keeps the edit', async () => {
    vi.mocked(AdminApiService.updateConfig).mockRejectedValue(new Error('disk full'))
    const { w } = await mountSettings()
    await workspacesDir(w).setValue('/data/ws')
    await buttonByText(w, /^save settings$/i).trigger('click')
    await flushPromises()
    expect(w.findAll('[role="alert"]').some((a) => a.text().includes('disk full'))).toBe(true)
    expect((workspacesDir(w).element as HTMLInputElement).value).toBe('/data/ws')
  })

  it('discards edits back to the loaded values', async () => {
    const { w } = await mountSettings()
    await workspacesDir(w).setValue('/data/ws')
    await buttonByText(w, /discard changes/i).trigger('click')
    await flushPromises()
    expect((workspacesDir(w).element as HTMLInputElement).value).toBe('/srv/ws')
    expect(w.text()).not.toContain('Unsaved changes')
  })

  it('keeps edits across categories and asks before leaving Settings with them', async () => {
    const { w, router } = await mountSettings()
    await workspacesDir(w).setValue('/data/ws')
    await router.push('/settings/search')
    expect(confirm).not.toHaveBeenCalled()
    await router.push('/settings/storage')
    await flushPromises()
    expect((workspacesDir(w).element as HTMLInputElement).value).toBe('/data/ws')

    confirm.mockResolvedValueOnce(false)
    await router.push('/dashboard')
    expect(confirm).toHaveBeenCalledTimes(1)
    expect(router.currentRoute.value.fullPath).toBe('/settings/storage')
  })

  it('offers a retry when the configuration cannot be loaded', async () => {
    vi.mocked(AdminApiService.fetchState).mockRejectedValueOnce(new Error('offline'))
    const { w } = await mountSettings()
    expect(w.text()).toContain('Could not load settings')
    expect(w.text()).toContain('offline')
    await buttonByText(w, /retry/i).trigger('click')
    await flushPromises()
    expect(workspacesDir(w).exists()).toBe(true)
  })

  it('opens Appearance as a tab of its own', async () => {
    const { w } = await mountSettings('/settings/appearance')
    const current = w.get('nav[aria-label="Settings"] a[aria-current="page"]')
    expect(current.text()).toBe('Appearance')
    expect(current.attributes('href')).toBe('/settings/appearance')
    expect(w.findComponent({ name: 'AppearanceSettings' }).isVisible()).toBe(true)
  })

  it('restarts the backend only after confirmation', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout'] })
    const { w } = await mountSettings()
    confirm.mockResolvedValueOnce(false)
    await buttonByText(w, /restart backend/i).trigger('click')
    await flushPromises()
    expect(AdminApiService.restartSystem).not.toHaveBeenCalled()
    await buttonByText(w, /restart backend/i).trigger('click')
    await flushPromises()
    expect(AdminApiService.restartSystem).toHaveBeenCalledTimes(1)
    vi.useRealTimers()
  })

  // The page waits for the new process instead of reloading at a fixed time; one that never comes back is said so.
  it('says so when the backend does not come back after a restart', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'Date'] })
    const { w } = await mountSettings()
    await buttonByText(w, /restart backend/i).trigger('click')
    await flushPromises()
    expect(toast.info).toHaveBeenCalledWith(expect.stringMatching(/reloads when the backend is back/i))
    for (let i = 0; i < 100; i++) {
      await vi.advanceTimersByTimeAsync(1000)
    }
    expect(AdminApiService.probeHealth).toHaveBeenCalled()
    expect(toast.error).toHaveBeenCalledWith(expect.stringMatching(/has not come back/i))
    vi.useRealTimers()
  })
})
