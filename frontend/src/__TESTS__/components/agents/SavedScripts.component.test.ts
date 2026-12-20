import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { useAgentsRefresh } from '../../../composables/agents/useAgentsRefresh'
import SavedScripts from '../../../components/agents/SavedScripts.vue'

const scripts = vi.hoisted(() => ({ list: vi.fn(), build: vi.fn(), cancel: vi.fn(), save: vi.fn(), remove: vi.fn(), panel: vi.fn() }))
vi.mock('../../../services/agents/scriptsService', () => ({ ScriptsService: scripts }))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

const row = (over: Record<string, unknown> = {}) => ({ id: 'sum', title: 'Sum', request: 'sum the values', source: 'router', read: 'summary', code: 'print("<b>x</b>")', tool: 'script_sum', ...over })
const answer = (list: unknown[]) => ({ enabled: true, scripts: list, max: 12 })

describe('SavedScripts', () => {
  beforeEach(() => vi.clearAllMocks())

  it('draws nothing when there is no script, or when the stack cannot say', async () => {
    scripts.list.mockResolvedValue(answer([]))
    expect((await mountList()).find('[data-test="saved-scripts"]').exists()).toBe(false)
    scripts.list.mockRejectedValue(new Error('down'))
    expect((await mountList()).find('[data-test="saved-scripts"]').exists()).toBe(false)
  })

  it('marks a script over an MCP read, and says in its own words why a gone one is gone', async () => {
    scripts.list.mockResolvedValue(answer([row({ id: 'm', source: 'nodeherder', read: 'devices', source_kind: 'mcp', gone: true }), row({ id: 'h' })]))
    const w = await mountList()
    const rows = w.findAll('[data-test="saved-script-row"]')
    expect(rows[0]!.text()).toContain('nodeherder · devices (MCP)')
    expect(rows[0]!.get('[data-test="saved-script-gone"]').text()).toContain('server')
    expect(rows[1]!.text()).not.toContain('(MCP)')
  })

  it('says how each last run went, in the core\'s words, and that a source is gone', async () => {
    scripts.list.mockResolvedValue(answer([row(), row({ id: 'b', problem: 'The data no longer has the shape the script was written for. Ask the assistant to rebuild this script.', last_run: '2026-12-18T10:00:00Z' }), row({ id: 'c', gone: true })]))
    const w = await mountList()
    expect(w.findAll('[data-test="saved-script-row"]')).toHaveLength(3)
    expect(w.get('[data-test="saved-script-problem"]').text()).toContain('rebuild')
    expect(w.get('[data-test="saved-script-gone"]').text()).toContain('source')
  })

  it('shows the script as escaped text only when asked', async () => {
    scripts.list.mockResolvedValue(answer([row()]))
    const w = await mountList()
    expect(w.find('[data-test="saved-script-code"]').exists()).toBe(false)
    await w.get('[data-test="saved-script-show"]').trigger('click')
    const code = w.get('[data-test="saved-script-code"]')
    expect(code.text()).toBe('print("<b>x</b>")')
    expect(code.find('b').exists()).toBe(false)
  })

  it('drafts a panel over a script and draws it in the panel draft card, nothing saved', async () => {
    scripts.list.mockResolvedValue(answer([row()]))
    scripts.panel.mockResolvedValue({ id: 'sum', title: 'Sum', every: 60, pieces: [{ kind: 'number', title: 'Sum', tool: 'script_sum' }] })
    const w = await mountList()
    await w.get('[data-test="saved-script-panel"]').trigger('click')
    await flushPromises()
    expect(scripts.panel).toHaveBeenCalledWith('sum')
    expect(w.get('[data-test="panel-draft-card"]').text()).toContain('Sum')
  })

  it('says why a script cannot be drawn and leaves the row as it was', async () => {
    scripts.list.mockResolvedValue(answer([row()]))
    scripts.panel.mockRejectedValue(new Error('the script printed nothing a panel can draw'))
    const w = await mountList()
    await w.get('[data-test="saved-script-panel"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="saved-script-panel-error"]').text()).toContain('nothing a panel can draw')
    expect(w.find('[data-test="panel-draft-card"]').exists()).toBe(false)
  })

  it('removes only after a second press, then reads the list again', async () => {
    scripts.list.mockResolvedValueOnce(answer([row()])).mockResolvedValue(answer([]))
    scripts.remove.mockResolvedValue(undefined)
    const w = await mountList()
    await w.get('[data-test="saved-script-remove"]').trigger('click')
    expect(scripts.remove).not.toHaveBeenCalled()
    expect(w.get('[data-test="saved-script-confirm-note"]').text()).toContain('Panels that show only this script are removed with it')
    const before = useAgentsRefresh().tick.value
    await w.get('[data-test="saved-script-confirm"]').trigger('click')
    await flushPromises()
    expect(scripts.remove).toHaveBeenCalledWith('sum')
    expect(w.find('[data-test="saved-scripts"]').exists()).toBe(false)
    // The Panels list and Recent changes read themselves again off the same signal, so a removed panel is not left listed.
    expect(useAgentsRefresh().tick.value).toBeGreaterThan(before)
    expect(toast.success.mock.calls[0]![0]).toContain('the panels that showed only it')
  })
})

async function mountList() {
  const w = mount(SavedScripts, { global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}
