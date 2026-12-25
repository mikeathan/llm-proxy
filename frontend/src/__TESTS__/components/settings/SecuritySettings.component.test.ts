import type { SettingsTab } from '../../../types/admin'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { AdminApiService } from '../../../services/admin/adminService'
import type { HostSettings, SandboxingConfig } from '../../../types/admin'

vi.mock('../../../services/admin/adminService', () => ({
  AdminApiService: {
    fetchHostSettings: vi.fn(),
    updateHostSettings: vi.fn(),
    clearRuntimeData: vi.fn(),
    factoryReset: vi.fn(),
    wipeout: vi.fn(),
    restartSystem: vi.fn(),
  },
}))
const confirm = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }))
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

import SecuritySettings from '../../../components/settings/SecuritySettings.vue'
import BaseToggle from '../../../components/common/buttons/BaseToggle.vue'

const SANDBOX: SandboxingConfig = {
  enabled: true,
  functional: true,
  max_memory_mb: 2048,
  max_storage_gb: 10,
  filesystem: true,
  network: true,
  egress_proxy: 0,
}
const settings = (patch: Partial<SandboxingConfig> = {}): HostSettings => ({ sandboxing: { ...SANDBOX, ...patch } })

async function mountSecurity(host = settings(), section: SettingsTab = 'limits') {
  vi.mocked(AdminApiService.fetchHostSettings).mockResolvedValue(structuredClone(host))
  const onDirty = vi.fn()
  const w = mount(SecuritySettings, {
    props: { section },
    attrs: { onDirtyChange: onDirty },
    global: { stubs: { TerminalMonitor: true, SavedKeysCard: true, Icon: true } },
  })
  await flushPromises()
  // Switch order on the page: master, workspace file confinement, agent network, Unix sockets.
  const [master, filesystem, network, unixSockets] = w.findAllComponents(BaseToggle)
  // The save row shows only while there is something to save, so a clean page has no Save button at all.
  const save = () => w.findAll('button').find((b) => /save/i.test(b.text()))!
  return { w, onDirty, master: master!, filesystem: filesystem!, network: network!, unixSockets: unixSockets!, save }
}

describe('SecuritySettings', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(AdminApiService.updateHostSettings).mockImplementation(async (h) => h)
  })

  it('loads the host policy and offers nothing to save until it changes', async () => {
    const { save } = await mountSecurity()
    expect(AdminApiService.fetchHostSettings).toHaveBeenCalledTimes(1)
    expect(save()).toBeUndefined()
  })

  it('turns the master off only after confirmation, then saves the whole policy', async () => {
    const { master, save } = await mountSecurity()
    confirm.mockResolvedValueOnce(false)
    master.vm.$emit('update:modelValue', false)
    await flushPromises()
    expect(save()).toBeUndefined()

    confirm.mockResolvedValueOnce(true)
    master.vm.$emit('update:modelValue', false)
    await flushPromises()
    await save().trigger('click')
    await flushPromises()
    expect(AdminApiService.updateHostSettings).toHaveBeenCalledWith({ sandboxing: expect.objectContaining({ enabled: false }) })
    expect(toast.success).toHaveBeenCalled()
  })

  it('confirms restricting the agent network as a destructive change', async () => {
    const { network } = await mountSecurity()
    confirm.mockResolvedValueOnce(true)
    network.vm.$emit('update:modelValue', false)
    await flushPromises()
    expect(confirm).toHaveBeenCalledWith(expect.objectContaining({ type: 'error' }))
  })

  it('lets a legacy install decide the network switch from its banner', async () => {
    const { w, save } = await mountSecurity(settings({ network: undefined }))
    await w.findAll('button').find((b) => /^restrict network$/i.test(b.text()))!.trigger('click')
    await save().trigger('click')
    await flushPromises()
    expect(AdminApiService.updateHostSettings).toHaveBeenCalledWith({ sandboxing: expect.objectContaining({ network: false }) })
  })

  it('shows a failed save next to the Save button, keeping the edit', async () => {
    vi.mocked(AdminApiService.updateHostSettings).mockRejectedValue(new Error('read-only fs'))
    const { w, filesystem, save } = await mountSecurity()
    filesystem.vm.$emit('update:modelValue', false)
    await flushPromises()
    await save().trigger('click')
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toContain('read-only fs')
    expect(save().attributes('disabled')).toBeUndefined()
  })

  it('reports unsaved edits to the page and discards them', async () => {
    const { w, onDirty, filesystem, save } = await mountSecurity()
    expect(onDirty).toHaveBeenLastCalledWith(false)
    filesystem.vm.$emit('update:modelValue', false)
    await flushPromises()
    expect(onDirty).toHaveBeenLastCalledWith(true)
    await w.findAll('button').find((b) => /discard/i.test(b.text()))!.trigger('click')
    await flushPromises()
    expect(onDirty).toHaveBeenLastCalledWith(false)
    expect(save()).toBeUndefined()
  })

  it('monitors terminal sessions only while the section is showing', async () => {
    expect((await mountSecurity(settings(), 'limits')).w.findComponent({ name: 'TerminalMonitor' }).exists()).toBe(true)
    expect((await mountSecurity(settings(), 'security')).w.findComponent({ name: 'TerminalMonitor' }).exists()).toBe(false)
  })

  it.each([
    [/clear runtime data/i, 'clearRuntimeData'],
    [/factory reset/i, 'factoryReset'],
    [/wipeout/i, 'wipeout'],
  ] as const)('runs %s only after confirmation', async (label, call) => {
    vi.mocked(AdminApiService[call]).mockResolvedValue({ key_externally_managed: false } as never)
    const { w } = await mountSecurity()
    const button = () => w.findAll('button').find((b) => label.test(b.text()))!
    confirm.mockResolvedValueOnce(false)
    await button().trigger('click')
    await flushPromises()
    expect(AdminApiService[call]).not.toHaveBeenCalled()
    confirm.mockResolvedValueOnce(true)
    await button().trigger('click')
    await flushPromises()
    expect(AdminApiService[call]).toHaveBeenCalledTimes(1)
  })

  // Security is two short sections: the sandbox policy with what the host enforces, and limits with maintenance.
  describe('sections', () => {
    const shown = (w: Awaited<ReturnType<typeof mountSecurity>>['w']) =>
      w.findAll('section').filter((p) => !p.attributes('style')?.includes('display: none')).map((p) => p.get('h2').text().replace(/^\d+\s*—?\s*/, '').toLowerCase())

    it('shows the sandbox policy and what the host enforces under Security', async () => {
      expect(shown((await mountSecurity(settings(), 'security')).w)).toEqual(['sandboxing', 'effective enforcement'])
    })

    it('shows the limits, the live terminals and the resets under Limits', async () => {
      expect(shown((await mountSecurity(settings(), 'limits')).w)).toEqual(['resource limits', 'reset controls'])
    })

    it('keeps the save row in view wherever there is an unsaved sandbox edit', async () => {
      const { w, master } = await mountSecurity(settings(), 'limits')
      const saveRow = () => w.find('[data-test="settings-actions"]')
      expect(saveRow().exists()).toBe(false)
      confirm.mockResolvedValueOnce(true)
      await master.setValue(false)
      await flushPromises()
      expect(saveRow().exists()).toBe(true)
      expect(saveRow().attributes('style') ?? '').not.toContain('display: none')
    })
  })

  // The server replaces the sandboxing block with what the page sends, so a page that rebuilt the block without this key would reset
  // the operator's opt-out the next time any switch was saved.
  it('keeps the Unix-socket opt-out when an unrelated switch is saved', async () => {
    const { filesystem, save } = await mountSecurity(settings({ unix_sockets: true }), 'security')
    filesystem.vm.$emit('update:modelValue', false)
    await flushPromises()
    await save().trigger('click')
    await flushPromises()
    const sent = vi.mocked(AdminApiService.updateHostSettings).mock.calls[0]![0]
    expect(sent.sandboxing.unix_sockets).toBe(true)
    expect(sent.sandboxing.filesystem).toBe(false)
  })

  it('saves the Unix-socket switch as an explicit value, and leaves it out until it is touched', async () => {
    const { unixSockets, save } = await mountSecurity(settings(), 'security')
    expect(unixSockets.props('modelValue')).toBe(false)
    unixSockets.vm.$emit('update:modelValue', true)
    await flushPromises()
    await save().trigger('click')
    await flushPromises()
    expect(vi.mocked(AdminApiService.updateHostSettings).mock.calls[0]![0].sandboxing.unix_sockets).toBe(true)
  })

  it('holds commands to the egress proxy only while there is a proxy, and saves the choice', async () => {
    const toggle = (w: Awaited<ReturnType<typeof mountSecurity>>['w']) => w.findAllComponents(BaseToggle).find((t) => t.props('label') === 'Commands may only use the egress proxy')!
    const without = await mountSecurity(settings({ egress_only: true }), 'security')
    expect(toggle(without.w).props('disabled')).toBe(true)
    expect(toggle(without.w).props('modelValue')).toBe(false)
    expect(without.w.text()).toContain('Set an egress proxy port first')

    const { w, save } = await mountSecurity(settings({ egress_proxy: 4002 }), 'security')
    toggle(w).vm.$emit('update:modelValue', true)
    await flushPromises()
    await save().trigger('click')
    await flushPromises()
    expect(vi.mocked(AdminApiService.updateHostSettings).mock.lastCall![0].sandboxing.egress_only).toBe(true)
  })

  it('says what the host enforces for Unix sockets, so a refusal has a visible cause', async () => {
    const host: HostSettings = { ...settings(), effective: { provider: 'landlock', filesystem: { mechanism: 'landlock' }, network: { mechanism: 'none' }, unix_sockets: { mechanism: 'seccomp', reason: 'refused' } } }
    const { w } = await mountSecurity(host, 'security')
    expect(w.text()).toContain('Unix sockets')
    expect(w.text()).toContain('Effective: Blocked')
  })

  it('says which connections are limited, not that all of them are blocked', async () => {
    const host: HostSettings = { ...settings(), effective: { provider: 'landlock', filesystem: { mechanism: 'landlock' }, network: { mechanism: 'none' }, shell_ports: { mechanism: 'landlock', reason: 'cannot connect to TCP port 4001' } } }
    const { w } = await mountSecurity(host, 'security')
    expect(w.text()).toContain('Limited (landlock): cannot connect to TCP port 4001')
  })

  it('says when the host cannot refuse signals to other programs', async () => {
    const host: HostSettings = { ...settings(), effective: { provider: 'landlock', filesystem: { mechanism: 'landlock' }, network: { mechanism: 'none' }, signals: { mechanism: 'none', reason: 'needs kernel 6.12' } } }
    const { w } = await mountSecurity(host, 'security')
    expect(w.text()).toContain('Stopping other programs')
    expect(w.text()).toContain('Not blocked: needs kernel 6.12')
  })

  it('says when a program can read the keys of other programs', async () => {
    const host: HostSettings = { ...settings(), effective: { provider: 'seatbelt', filesystem: { mechanism: 'seatbelt' }, network: { mechanism: 'seatbelt' }, environments: { mechanism: 'none', reason: 'this macOS version does not refuse it' } } }
    const { w } = await mountSecurity(host, 'security')
    expect(w.text()).toContain('Reading other programs’ keys')
    expect(w.text()).toContain('Not blocked: this macOS version does not refuse it')
  })
})
