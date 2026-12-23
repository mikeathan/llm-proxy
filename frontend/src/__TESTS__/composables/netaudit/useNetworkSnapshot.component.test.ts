import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, type Ref } from 'vue'
import { AUDITOR_PROFILE } from '../../../constants/netaudit'
import { useNetworkSnapshot } from '../../../composables/netaudit/useNetworkSnapshot'
import { NetauditService } from '../../../services/netaudit/netauditService'

const dispatcher = vi.hoisted(() => ({ automations: null as unknown, fetchAutomations: vi.fn() }))
vi.mock('../../../services/netaudit/netauditService', () => ({ NetauditService: { overview: vi.fn() } }))
vi.mock('../../../composables/automation/useDispatcher', async () => {
  const { ref } = await import('vue')
  dispatcher.automations = ref([])
  return { useDispatcher: () => dispatcher }
})

const overview = vi.mocked(NetauditService.overview)
const automations = () => dispatcher.automations as Ref<unknown[]>
const audit = () => ({ profile: AUDITOR_PROFILE, workspace: 'ws', name: 'nightly' })
const Card = defineComponent({ setup() { useNetworkSnapshot(); return () => h('div') } })

beforeEach(() => {
  vi.clearAllMocks()
  automations().value = []
  dispatcher.fetchAutomations.mockResolvedValue(undefined)
  overview.mockResolvedValue({ posture: 'quiet' } as never)
})

describe('useNetworkSnapshot', () => {
  it('reads once for several cards, and reads again for the next board after all were removed', async () => {
    const a = mount(Card)
    const b = mount(Card)
    await flushPromises()
    expect(overview).toHaveBeenCalledTimes(1)
    a.unmount()
    b.unmount()
    const c = mount(Card)
    await flushPromises()
    expect(overview).toHaveBeenCalledTimes(2)
    c.unmount()
  })

  it('waits for the automations, so the first read already names the audit', async () => {
    dispatcher.fetchAutomations.mockImplementation(async () => { automations().value = [audit()] })
    const w = mount(Card)
    await flushPromises()
    expect(overview.mock.calls).toEqual([[{ workspaceId: 'ws', automation: 'nightly' }]])
    w.unmount()
  })

  it('reads again when an audit appears, and not when a poll brings the same one', async () => {
    const w = mount(Card)
    await flushPromises()
    automations().value = [audit()]
    await flushPromises()
    expect(overview).toHaveBeenCalledTimes(2)
    automations().value = [audit()]
    await flushPromises()
    expect(overview).toHaveBeenCalledTimes(2)
    w.unmount()
  })

  it('still reads the overview when the automations cannot be read', async () => {
    dispatcher.fetchAutomations.mockRejectedValue(new Error('down'))
    const w = mount(Card)
    await flushPromises()
    expect(overview).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('does not start reading when the last card left before the automations came', async () => {
    const w = mount(Card)
    w.unmount()
    await flushPromises()
    expect(overview).not.toHaveBeenCalled()
  })
})
