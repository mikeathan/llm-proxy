import { describe, it, expect, afterEach } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '../../../../router'
import { useConfirm } from '../../../../composables/ui/useConfirm'
import AutomationList from '../../../../components/AgentIde/automation/AutomationList.vue'
import type { Automation } from '../../../../types/dispatcher'

const auto = (name: string, over: Partial<Automation> = {}): Automation =>
  ({ id: `ws/${name}`, workspace: 'ws', name, task_file: 't.md', strategy: 'persistent', trigger: 'interval', trigger_value: '1h', model: 'qwen', ...over })

const mounted: VueWrapper[] = []
async function mountList(automations: Automation[]) {
  const router = createAppRouter(createMemoryHistory())
  await router.push('/automations')
  const w = mount(AutomationList, { props: { automations, loading: false }, global: { plugins: [router], stubs: { Icon: true, BrandMark: true } }, attachTo: document.body })
  mounted.push(w)
  await flushPromises()
  return w
}
const row = (w: VueWrapper, name: string) => w.findAll('tbody tr').find((r) => r.text().includes(name))!
const named = (w: VueWrapper, label: string) => w.find(`button[aria-label="${label}"]`)
const byText = (w: VueWrapper, text: string) => w.findAll('button').find((b) => b.text() === text)!

describe('AutomationList', () => {
  afterEach(() => {
    mounted.splice(0).forEach((w) => w.unmount())
    document.body.innerHTML = ''
  })

  it('links each automation and shows its workspace, schedule, model and status', async () => {
    const w = await mountList([auto('nightly')])
    const r = row(w, 'nightly')
    expect(r.find('a').attributes('href')).toBe('/automations/ws%2Fnightly')
    expect(r.text()).toContain('ws')
    expect(r.text()).toContain('Every hour')
    expect(r.text()).toContain('qwen')
    expect(r.text()).toContain('Idle')
  })

  it('shows when each scheduled automation next runs, on the server clock, and a dash for a manual one', async () => {
    const w = await mountList([auto('nightly', { next_run_at: '2026-10-12T07:30:00+01:00' }), auto('by-hand', { trigger: 'manual', trigger_value: '' })])
    expect(w.text()).toContain('Next run (server time)')
    expect(row(w, 'nightly').text()).toContain('Mon 12 Oct, 07:30')
    expect(row(w, 'by-hand').text()).not.toMatch(/\d{2}:\d{2}/)
    expect(row(w, 'by-hand').text()).toContain('—')
  })

  // Carried over from AutomationsPanel: the backend's `queued` / `queue_position`
  // fields drive the badge; running wins over queued.
  it('shows the queue position from `queued`, and running over queued', async () => {
    const w = await mountList([auto('a', { queued: true, queue_position: 3 }), auto('b', { is_running: true, queued: true })])
    expect(row(w, 'a').text()).toContain('Queued #3')
    expect(row(w, 'b').text()).toContain('Running')
    expect(row(w, 'b').text()).not.toContain('Queued')
  })

  it('offers cancelling only a queued run, after confirming', async () => {
    const w = await mountList([auto('a', { queued: true, queue_position: 1 }), auto('b', { is_running: true })])
    expect(named(w, 'Cancel queued run of b').exists()).toBe(false)
    await named(w, 'Cancel queued run of a').trigger('click')
    await flushPromises()
    expect(w.emitted('cancel-queued')).toBeUndefined()
    useConfirm().handleConfirm()
    await flushPromises()
    expect(w.emitted('cancel-queued')).toEqual([[expect.objectContaining({ name: 'a' })]])
  })

  it('runs or stops, and locks the rest of a busy workspace', async () => {
    const w = await mountList([auto('a', { is_running: true }), auto('b'), auto('c', { workspace: 'lab', id: 'lab/c' })])
    await w.find('[data-test="group-quiet"] button').trigger('click')
    await named(w, 'Stop a').trigger('click')
    expect(w.emitted('stop')).toEqual([[expect.objectContaining({ name: 'a' })]])
    expect(named(w, 'Run b').attributes('disabled')).toBeDefined()
    expect(named(w, 'Delete b').attributes('disabled')).toBeDefined()
    expect(row(w, 'b').find('a[aria-label="Edit b"]').exists()).toBe(false)
    await named(w, 'Run c').trigger('click')
    expect(w.emitted('run')).toEqual([[expect.objectContaining({ name: 'c' })]])
  })

  it('deletes only after confirming', async () => {
    const w = await mountList([auto('a')])
    await named(w, 'Delete a').trigger('click')
    await flushPromises()
    expect(w.emitted('delete')).toBeUndefined()
    useConfirm().handleConfirm()
    await flushPromises()
    expect(w.emitted('delete')).toEqual([[expect.objectContaining({ name: 'a' })]])
  })

  it('filters by workspace and search', async () => {
    const w = await mountList([auto('nightly'), auto('hourly', { workspace: 'lab', id: 'lab/hourly' })])
    await w.get('select[aria-label="Workspace"]').setValue('lab')
    expect(w.findAll('tbody tr')).toHaveLength(1)
    await w.get('select[aria-label="Workspace"]').setValue('')
    await w.get('input[type="search"]').setValue('night')
    expect(w.findAll('tbody tr').map((r) => r.text())).toEqual([expect.stringContaining('nightly')])
  })

  describe('select mode', () => {
    const tick = (w: VueWrapper, label: string) => w.get<HTMLInputElement>(`input[aria-label="${label}"]`)
    const fleet = () => [
      auto('a'),
      auto('b'),
      auto('c', { workspace: 'lab', id: 'lab/c' }),
      auto('d', { workspace: 'busy', id: 'busy/d', is_running: true }),
      auto('e', { workspace: 'busy', id: 'busy/e' }),
    ]

    it('shows checkboxes only after Select, and swaps the row actions for them', async () => {
      const w = await mountList(fleet())
      expect(w.find('tbody input[type="checkbox"]').exists()).toBe(false)
      await w.get('button[aria-label="Select automations"]').trigger('click')
      expect(w.findAll('tbody input[type="checkbox"]')).toHaveLength(5)
      expect(named(w, 'Delete a').exists()).toBe(false)
    })

    it('locks rows that cannot be deleted, and select all skips them', async () => {
      const w = await mountList(fleet())
      await w.get('button[aria-label="Select automations"]').trigger('click')
      expect(tick(w, 'Select d').element.disabled).toBe(true)
      expect(tick(w, 'Select e').element.disabled).toBe(true)
      await tick(w, 'Select all').setValue(true)
      expect(w.text()).toContain('3 selected')
      expect(tick(w, 'Select all').element.checked).toBe(true)
      expect(tick(w, 'Select e').element.checked).toBe(false)
    })

    it('shows select all as partly ticked for a partial pick', async () => {
      const w = await mountList(fleet())
      await w.get('button[aria-label="Select automations"]').trigger('click')
      await tick(w, 'Select a').setValue(true)
      expect(tick(w, 'Select all').element.indeterminate).toBe(true)
    })

    it('deletes the selection together, only after confirming, then leaves select mode', async () => {
      const w = await mountList(fleet())
      await w.get('button[aria-label="Select automations"]').trigger('click')
      await tick(w, 'Select a').setValue(true)
      await tick(w, 'Select c').setValue(true)
      await byText(w, 'Delete selected').trigger('click')
      await flushPromises()
      expect(w.emitted('delete-many')).toBeUndefined()
      expect(useConfirm().options.value.title).toBe('Delete 2 automations?')
      expect(useConfirm().options.value.message).toContain('c, a') // table order: workspace, then name
      useConfirm().handleConfirm()
      await flushPromises()
      expect(w.emitted('delete-many')).toEqual([[[expect.objectContaining({ name: 'c' }), expect.objectContaining({ name: 'a' })]]])
      expect(w.find('tbody input[type="checkbox"]').exists()).toBe(false)
    })

    it('never deletes a ticked row the filter has hidden', async () => {
      const w = await mountList(fleet())
      await w.get('button[aria-label="Select automations"]').trigger('click')
      await tick(w, 'Select a').setValue(true)
      await w.get('input[type="search"]').setValue('b')
      expect(w.text()).toContain('0 selected')
      expect(byText(w, 'Delete selected').attributes('disabled')).toBeDefined()
    })
  })

  it('invites creating the first automation', async () => {
    const w = await mountList([])
    expect(w.text()).toContain('No automations yet')
    expect(w.find('a[href="/automations/new"]').exists()).toBe(true)
  })

  // The compiled heartbeat is configured in the workspace's Heartbeat section: editing or deleting it here would
  // only collide with that, so its row points there instead.
  it('sends the heartbeat to its own settings instead of offering edit and delete', async () => {
    const w = await mountList([auto('heartbeat'), auto('nightly')])
    const heartbeat = row(w, 'heartbeat')
    expect(heartbeat.find('a[aria-label="Heartbeat settings of ws"]').attributes('href')).toBe('/workspaces/ws/heartbeat')
    expect(heartbeat.find('a[aria-label="Edit heartbeat"]').exists()).toBe(false)
    expect(named(w, 'Delete heartbeat').exists()).toBe(false)
    expect(named(w, 'Delete nightly').exists()).toBe(true)
    expect(row(w, 'nightly').find('a[aria-label="Edit nightly"]').exists()).toBe(true)
  })

  // A phone reads the list at a glance: each row says how the automation last went, in words (review 2026-11-26, M2).
  it('says how each automation last went: worked, failed, running or not run yet', async () => {
    const w = await mountList([
      auto('ok', { history: [{ id: 'r1', timestamp: '2026-11-25T02:00:00Z', error: '', duration_ms: 247_000 } as never] }),
      auto('bad', { history: [{ id: 'r2', timestamp: '2026-11-25T02:00:00Z', error: 'model would not start' } as never] }),
      auto('busy', { is_running: true }),
      auto('new'),
    ])
    await w.find('[data-test="group-quiet"] button').trigger('click')
    const summary = (name: string) => w.findAll('[data-test="automation-row"]').find((r) => r.text().includes(name))!.text()
    expect(summary('ok')).toMatch(/Every hour · worked .* in 4m 7s/)
    expect(summary('bad')).toMatch(/failed /)
    expect(summary('busy')).toContain('running now')
    expect(summary('new')).toContain('not run yet')
    expect(row(w, 'ok').text()).toMatch(/worked .* in 4m 7s/)
  })

  describe('groups by need', () => {
    const ran = (over: object) => ({ id: 'r', automation_name: 'x', timestamp: '2026-10-12T07:00:00Z', output: '', error: '', ...over })
    it('puts each automation under Needs you, Failing, Running or Quiet and hides empty groups', async () => {
      const w = await mountList([
        auto('warned', { history: [ran({ warnings: ['no place to send'] }) as never] }),
        auto('broke', { history: [ran({ error: 'search is not configured' }) as never], last_error: 'search is not configured' }),
        auto('busy', { is_running: true }),
        auto('fine', { history: [ran({}) as never] }),
      ])
      expect(w.find('[data-test="group-needs"]').text()).toContain('warned')
      expect(w.find('[data-test="group-failing"]').text()).toContain('broke')
      expect(w.find('[data-test="group-running"]').text()).toContain('busy')
      expect(w.find('[data-test="group-quiet"]').text()).not.toContain('fine')
      await w.find('[data-test="group-quiet"] button').trigger('click')
      expect(w.find('[data-test="group-quiet"]').text()).toContain('fine')
    })
    it('draws only Quiet, open, when nothing needs a look', async () => {
      const w = await mountList([auto('fine')])
      expect(w.find('[data-test="group-needs"]').exists()).toBe(false)
      expect(w.find('[data-test="group-quiet"]').text()).toContain('fine')
    })
  })
})
