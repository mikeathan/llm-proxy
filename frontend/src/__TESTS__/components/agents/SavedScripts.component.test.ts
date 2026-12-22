import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { useAgentsRefresh } from '../../../composables/agents/useAgentsRefresh'
import SavedScripts from '../../../components/agents/SavedScripts.vue'
import { useLastWorkspace } from '../../../composables/ui/useLastWorkspace'
import { takeStaged } from '../../../composables/assistant/useComposerDraft'
import { scriptTargetFor, clearScriptTarget } from '../../../utils/assistant/scriptChange'

const scripts = vi.hoisted(() => ({ list: vi.fn(), build: vi.fn(), cancel: vi.fn(), save: vi.fn(), remove: vi.fn(), panel: vi.fn(), update: vi.fn() }))
vi.mock('../../../services/agents/scriptsService', () => ({ ScriptsService: scripts }))
const panelsApi = vi.hoisted(() => ({ list: vi.fn() }))
vi.mock('../../../services/agents/panelsService', () => ({ PanelsService: panelsApi }))
const push = vi.hoisted(() => vi.fn())
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), info: vi.fn(), undoable: vi.fn() }))
vi.mock('../../../services/agents/housekeepingService', () => ({ ChangesService: { list: vi.fn().mockResolvedValue({ changes: [] }), undo: vi.fn() } }))
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

const row = (over: Record<string, unknown> = {}) => ({ id: 'sum', title: 'Sum', request: 'sum the values', source: 'router', read: 'summary', code: 'print("<b>x</b>")', tool: 'script_sum', ...over })
const answer = (list: unknown[]) => ({ enabled: true, scripts: list, max: 12 })

describe('SavedScripts', () => {
  beforeEach(() => { vi.clearAllMocks(); panelsApi.list.mockResolvedValue({ enabled: true, panels: [], tools: [] }) })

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

  it('says how many scripts are kept, and which panels show each', async () => {
    scripts.list.mockResolvedValue(answer([row({ panels: ['Garden', 'Home'] }), row({ id: 'b' })]))
    const w = await mountList()
    expect(w.get('[data-test="saved-scripts-count"]').text()).toBe('Scripts · 2 of 12 saved · 1 on no panel')
    expect(w.findAll('[data-test="saved-script-panels"]').map((x) => x.text())).toEqual(['Shown by Garden, Home', 'On no panel'])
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
    await choose(w, 'saved-script-remove')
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

  it('switches a script off and on and says what that does to its panels', async () => {
    scripts.list.mockResolvedValue(answer([row()]))
    scripts.update.mockResolvedValue(row({ off: true }))
    const w = await mountList()
    await w.get('[data-test="saved-script-menu"]').trigger('click')
    expect(w.get('[data-test="saved-script-toggle"]').text()).toBe('Switch off')
    await w.get('[data-test="saved-script-toggle"]').trigger('click')
    await flushPromises()
    expect(scripts.update).toHaveBeenCalledWith('sum', { off: true })
    expect(toast.success.mock.calls[toast.success.mock.calls.length - 1]![0]).toContain('switched off')
  })

  it('shows an off script as off and does not offer a panel over it', async () => {
    scripts.list.mockResolvedValue(answer([row({ off: true })]))
    const w = await mountList()
    expect(w.get('[data-test="saved-script-off"]').text()).toBe('Switched off')
    await w.get('[data-test="saved-script-menu"]').trigger('click')
    expect(w.get('[data-test="saved-script-toggle"]').text()).toBe('Switch on')
    expect(w.get('[data-test="saved-script-panel"]').attributes('disabled')).toBeDefined()
  })

  it('renames a script and keeps what a panel reads it by', async () => {
    scripts.list.mockResolvedValue(answer([row()]))
    scripts.update.mockResolvedValue(row({ title: 'Total' }))
    const w = await mountList()
    await choose(w, 'saved-script-rename')
    await w.get('[data-test="saved-script-title-input"]').setValue('  Total ')
    await w.get('[data-test="saved-script-rename-form"]').trigger('submit')
    await flushPromises()
    expect(scripts.update).toHaveBeenCalledWith('sum', { title: 'Total' })
    expect(w.find('[data-test="saved-script-rename-form"]').exists()).toBe(false)
  })

  it('does not call the server when the title is empty or unchanged', async () => {
    scripts.list.mockResolvedValue(answer([row()]))
    const w = await mountList()
    await choose(w, 'saved-script-rename')
    await w.get('[data-test="saved-script-title-input"]').setValue('  ')
    await w.get('[data-test="saved-script-rename-form"]').trigger('submit')
    expect(scripts.update).not.toHaveBeenCalled()
  })

  it('"Change it" fills the assistant\'s box with the build sentence, the keys its panels read and the build tool, preselects the script, and sends nothing', async () => {
    useLastWorkspace().remember('home')
    scripts.list.mockResolvedValue(answer([row({ request: 'the 5 largest by size' })]))
    panelsApi.list.mockResolvedValue({ enabled: true, tools: [], panels: [
      { id: 'p', title: 'P', pieces: [{ kind: 'table', title: 'T', tool: 'script_sum', path: '', columns: [{ label: 'Name', path: 'name' }, { label: 'Size', path: 'size_bytes' }] }, { kind: 'number', title: 'N', tool: 'router__x', path: 'ignored' }] },
      { id: 'q', title: 'Q', pieces: [{ kind: 'number', title: 'N', tool: 'script_sum', path: 'name' }] },
    ] })
    const w = await mountList()
    await w.get('[data-test="saved-script-change"]').trigger('click')
    await flushPromises()
    const staged = takeStaged('home')!
    expect(staged.text).toContain('over my router source, read summary')
    expect(staged.text).toContain('the 5 largest by size')
    expect(staged.text).toContain('Keep printing these keys, so its panels keep working: name, size_bytes.')
    expect(staged.text).not.toContain('ignored')
    expect(staged.text.endsWith('Change it so that ')).toBe(true)
    expect(staged.tool).toBe('propose_script_source')
    expect(scriptTargetFor('router', Date.now() + 1, 'k')?.id).toBe('sum')
    expect(push).toHaveBeenCalledWith(expect.objectContaining({ params: { ws: 'home' } }))
    clearScriptTarget()
  })

  it('still works when the panels cannot be read, with no keys sentence', async () => {
    useLastWorkspace().remember('home')
    scripts.list.mockResolvedValue(answer([row()]))
    panelsApi.list.mockRejectedValue(new Error('down'))
    const w = await mountList()
    await w.get('[data-test="saved-script-change"]').trigger('click')
    await flushPromises()
    expect(takeStaged('home')!.text).not.toContain('Keep printing')
    clearScriptTarget()
  })

  it('cuts a long old request and a long key list so the build tool takes the whole sentence', async () => {
    useLastWorkspace().remember('home')
    scripts.list.mockResolvedValue(answer([row({ request: 'x'.repeat(900) })]))
    panelsApi.list.mockResolvedValue({ enabled: true, tools: [], panels: [{ id: 'p', title: 'P', pieces: [{ kind: 'table', title: 'T', tool: 'script_sum', columns: Array.from({ length: 60 }, (_, i) => ({ label: 'c', path: `column_number_${i}` })) }] }] })
    const w = await mountList()
    await w.get('[data-test="saved-script-change"]').trigger('click')
    await flushPromises()
    expect(Array.from(takeStaged('home')!.text).length + 200, 'the owner can still add 200 characters').toBeLessThanOrEqual(600)
    clearScriptTarget()
  })

  it('a second press of Change it while the panels are being read stages nothing twice', async () => {
    useLastWorkspace().remember('home')
    scripts.list.mockResolvedValue(answer([row()]))
    let release: (v: unknown) => void = () => undefined
    panelsApi.list.mockReturnValue(new Promise((resolve) => { release = resolve }))
    const w = await mountList()
    await w.get('[data-test="saved-script-change"]').trigger('click')
    await w.get('[data-test="saved-script-change"]').trigger('click')
    release({ enabled: true, tools: [], panels: [] })
    await flushPromises()
    expect(push).toHaveBeenCalledTimes(1)
    expect(takeStaged('home')).not.toBeNull()
    expect(takeStaged('home')).toBeNull()
    clearScriptTarget()
  })

  it('does not offer Change it for a script whose source is gone', async () => {
    scripts.list.mockResolvedValue(answer([row({ gone: true })]))
    const w = await mountList()
    expect(w.get('[data-test="saved-script-change"]').attributes('disabled')).toBeDefined()
  })
})

// Switch off or on, Rename and Remove live in the row's ⋯ menu: open it, then press the item.
async function choose(w: VueWrapper, item: string) {
  await w.get('[data-test="saved-script-menu"]').trigger('click')
  await w.get(`[data-test="${item}"]`).trigger('click')
}

async function mountList() {
  const w = mount(SavedScripts, { global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}
