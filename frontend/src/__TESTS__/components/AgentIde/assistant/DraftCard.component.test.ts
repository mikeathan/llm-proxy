import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const dispatcher = vi.hoisted(() => ({ listAutomations: vi.fn(), createAutomation: vi.fn(), triggerAutomation: vi.fn() }))
const writer = vi.hoisted(() => ({ writeFile: vi.fn() }))
const router = vi.hoisted(() => ({ push: vi.fn() }))
vi.mock('../../../../services/automation/dispatcherService', () => ({ DispatcherService: dispatcher }))
vi.mock('../../../../composables/editor/useWorkspaceFileWriter', () => ({ useWorkspaceFileWriter: () => writer }))
vi.mock('vue-router', () => ({ useRouter: () => router }))

import DraftCard from '../../../../components/AgentIde/assistant/DraftCard.vue'
import { takeDraft } from '../../../../composables/assistant/useDraftHandoff'
import type { DraftCard as Card } from '../../../../types/setup'

const card = (over: Partial<Card> = {}): Card => ({
  name: 'nightly-scan', task: 'Scan 192.168.1.50 and report anything new.', trigger: { type: 'cron', value: '0 2 * * *' },
  tools: ['network_scan', 'network_findings'], notes: ['It runs on a schedule, not "when a device joins".'], workspace_id: 'ws', key: 'k', conversationId: 'c', ...over,
})

async function mountCard(c: Card) {
  const w = mount(DraftCard, { props: { card: c }, global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}

describe('DraftCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    dispatcher.listAutomations.mockResolvedValue([])
    writer.writeFile.mockResolvedValue('created')
    dispatcher.createAutomation.mockResolvedValue(undefined)
  })

  it('shows what will run, when, with which tools, and says nothing exists yet', async () => {
    const w = await mountCard(card())
    expect(w.get('[data-test="draft-when"]').text()).toBe('Every day at 02:00')
    expect(w.get('[data-test="draft-tools"]').text()).toBe('network_scan, network_findings')
    expect(w.get('[data-test="draft-note"]').text()).toContain('not "when a device joins"')
    expect(w.text()).toContain('Nothing exists until you save it')
  })

  it('shows every model-written field as text, never as markup', async () => {
    const w = await mountCard(card({ name: 'x', task: '<img src=x onerror=alert(1)>' }))
    expect(w.find('img').exists()).toBe(false)
    expect(w.get('[data-test="draft-task"]').text()).toContain('<img')
  })

  it('Save writes the task file, then creates the automation limited to the draft\'s tools', async () => {
    const w = await mountCard(card())
    await w.get('[data-test="draft-save"]').trigger('click')
    await flushPromises()
    expect(writer.writeFile).toHaveBeenCalledWith('ws', 'nightly-scan.md', 'Scan 192.168.1.50 and report anything new.')
    const [ws, payload] = dispatcher.createAutomation.mock.calls[0]!
    expect(ws).toBe('ws')
    expect(payload).toMatchObject({ name: 'nightly-scan', task_file: 'nightly-scan.md', trigger: { type: 'cron', value: '0 2 * * *' }, allowed_tools: ['network_scan', 'network_findings'] })
    expect(w.get('[data-test="draft-saved"]').text()).toContain('nightly-scan is on')
    expect(payload.skip_if_busy).toBe(false)
    expect(w.emitted('saved')).toHaveLength(1)
  })

  it('a card saved before a reload shows as saved, with no Save button', async () => {
    const w = await mountCard(card({ saved: true }))
    expect(w.get('[data-test="draft-saved"]').text()).toContain('nightly-scan is on')
    expect(w.find('[data-test="draft-save"]').exists()).toBe(false)
    expect(w.emitted('saved')).toBeUndefined()
  })

  it('Change it opens the new-automation form with this draft, and saves nothing', async () => {
    const w = await mountCard(card())
    await w.get('[data-test="draft-change"]').trigger('click')
    const [to] = router.push.mock.calls[0]!
    expect(to).toMatchObject({ name: 'automation-new', query: { workspace: 'ws' } })
    expect(takeDraft(to.query.draft)).toEqual({ name: 'nightly-scan', task: 'Scan 192.168.1.50 and report anything new.', trigger: { type: 'cron', value: '0 2 * * *' }, tools: ['network_scan', 'network_findings'], notes: ['It runs on a schedule, not "when a device joins".'], workspace_id: 'ws' })
    expect(writer.writeFile).not.toHaveBeenCalled()
    expect(dispatcher.createAutomation).not.toHaveBeenCalled()
  })

  it('a name already taken writes no file and says so', async () => {
    dispatcher.listAutomations.mockResolvedValue([{ workspace: 'ws', name: 'nightly-scan' }])
    const w = await mountCard(card())
    await w.get('[data-test="draft-save"]').trigger('click')
    await flushPromises()
    expect(writer.writeFile).not.toHaveBeenCalled()
    expect(dispatcher.createAutomation).not.toHaveBeenCalled()
    expect(w.get('[data-test="draft-error"]').text()).toContain('already exists')
  })

  it('declining to replace an existing task file creates nothing and leaves the draft offered', async () => {
    writer.writeFile.mockResolvedValue('cancelled')
    const w = await mountCard(card())
    await w.get('[data-test="draft-save"]').trigger('click')
    await flushPromises()
    expect(dispatcher.createAutomation).not.toHaveBeenCalled()
    expect(w.find('[data-test="draft-save"]').exists()).toBe(true)
  })

  it('a failed save shows the reason and can be tried again', async () => {
    dispatcher.createAutomation.mockRejectedValueOnce(new Error('invalid trigger'))
    const w = await mountCard(card())
    await w.get('[data-test="draft-save"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="draft-error"]').text()).toContain('invalid trigger')
    await w.get('[data-test="draft-save"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test="draft-saved"]').exists()).toBe(true)
  })

  it('after saving, Run it now starts it and Open goes to Automations', async () => {
    const w = await mountCard(card())
    await w.get('[data-test="draft-save"]').trigger('click')
    await flushPromises()
    await w.get('[data-test="draft-run"]').trigger('click')
    expect(dispatcher.triggerAutomation).toHaveBeenCalledWith('ws', 'nightly-scan')
    await w.get('[data-test="draft-open"]').trigger('click')
    expect(router.push).toHaveBeenCalled()
  })
})
