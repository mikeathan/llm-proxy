import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { useConfirm } from '../../../composables/ui/useConfirm'
import { useAgentsRefresh } from '../../../composables/agents/useAgentsRefresh'
import ScriptDraftCard from '../../../components/AgentIde/assistant/ScriptDraftCard.vue'
import SavedScripts from '../../../components/agents/SavedScripts.vue'

const scripts = vi.hoisted(() => ({ list: vi.fn(), build: vi.fn(), cancel: vi.fn(), save: vi.fn(), remove: vi.fn(), panel: vi.fn(), update: vi.fn(), change: vi.fn() }))
vi.mock('../../../services/agents/scriptsService', () => ({ ScriptsService: scripts }))
const panelsApi = vi.hoisted(() => ({ list: vi.fn() }))
vi.mock('../../../services/agents/panelsService', () => ({ PanelsService: panelsApi }))
const ask = vi.hoisted(() => vi.fn())
vi.mock('../../../composables/ui/useAskPanel', () => ({ useAskPanel: () => ({ ask }) }))
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), info: vi.fn(), undoable: vi.fn() }))
const changes = vi.hoisted(() => ({ list: vi.fn(), undo: vi.fn() }))
vi.mock('../../../services/agents/housekeepingService', () => ({ ChangesService: changes }))
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

const row = (over: Record<string, unknown> = {}) => ({ id: 'sum', title: 'Sum', request: 'sum the values', source: 'router', read: 'summary', code: 'print("<b>x</b>")', tool: 'script_sum', ...over })
const answer = (list: unknown[]) => ({ enabled: true, scripts: list, max: 12 })

describe('SavedScripts', () => {
  beforeEach(() => { vi.clearAllMocks(); localStorage.clear(); changes.list.mockResolvedValue({ changes: [] }); panelsApi.list.mockResolvedValue({ enabled: true, panels: [], tools: [] }) })

  it('says how a script comes to be when there is none, and never calls a failed read an empty list', async () => {
    scripts.list.mockResolvedValue(answer([]))
    expect((await mountList()).get('[data-test="saved-scripts-empty"]').text()).toContain('Ask the assistant')
    scripts.list.mockRejectedValue(new Error('down'))
    const w = await mountList()
    expect(w.find('[data-test="saved-scripts-empty"]').exists()).toBe(false)
    expect(w.get('[data-test="saved-scripts-failed"]').text()).toContain('down')
  })

  it('lists the newest code first, and the undated ones last, the later added before the earlier', async () => {
    scripts.list.mockResolvedValue(answer([row({ id: 'a', title: 'Old A' }), row({ id: 'b', title: 'Old B' }), row({ id: 'c', title: 'First', saved_at: '2026-12-20T09:00:00Z' }), row({ id: 'd', title: 'Second', saved_at: '2026-12-21T09:00:00Z' })]))
    const w = await mountList()
    expect(w.findAll('[data-test="saved-script-row"]').map((r) => r.get('[data-test="saved-script-title"]').text())).toEqual(['Second', 'First', 'Old B', 'Old A'])
    expect(w.findAll('[data-test="saved-script-when"]').map((x) => x.text().startsWith('· Built'))).toEqual([true, true, true, true])
    expect(w.findAll('[data-test="saved-script-when"]')[3]!.text()).toBe('· Built earlier')
  })

  it('removes the ticked scripts in one call after one question, and offers one Undo for all that went', async () => {
    const at = '2026-12-22T09:00:00Z'
    const gone = (kind: string, name: string) => ({ at, kind, name, action: 'removed', undoable: true })
    changes.list.mockResolvedValue({ changes: [gone('script', 'a'), gone('script', 'b'), gone('panel', 'garden')] })
    changes.undo.mockResolvedValue({ undone: 'back' })
    scripts.list.mockResolvedValue(answer([row({ id: 'a', panels: ['Garden'] }), row({ id: 'b' }), row({ id: 'c' })]))
    scripts.remove.mockResolvedValue({ scripts: ['a', 'b'], panels: ['garden'] })
    const w = await mountList()
    expect(w.find('[data-test="saved-script-tick"]').exists(), 'no ticks until Select').toBe(false)
    await select(w)
    expect(w.find('[data-test="saved-scripts-remove-selected"]').exists()).toBe(false)
    const ticks = w.findAll('[data-test="saved-script-tick"]')
    await ticks[1]!.setValue(true)
    await ticks[2]!.setValue(true)
    expect((w.get('[data-test="saved-scripts-all"]').element as HTMLInputElement).indeterminate).toBe(true)
    await w.get('[data-test="saved-scripts-remove-selected"]').trigger('click')
    const { isOpen, options, handleConfirm } = useConfirm()
    expect(isOpen.value).toBe(true)
    expect(options.value.message).toContain('Garden')
    expect(scripts.remove).not.toHaveBeenCalled()
    handleConfirm()
    await flushPromises()
    expect(scripts.remove).toHaveBeenCalledExactlyOnceWith(['b', 'a'])
    expect(toast.undoable).toHaveBeenCalledOnce()
    ;(toast.undoable.mock.calls[0]![1] as () => void)()
    await flushPromises()
    expect(changes.undo.mock.calls.map((c) => c[0].name)).toEqual(['a', 'b', 'garden'])
  })

  it('selects all and none, and Cancel removes nothing', async () => {
    scripts.list.mockResolvedValue(answer([row({ id: 'a' }), row({ id: 'b' })]))
    const w = await mountList()
    await select(w)
    await w.get('[data-test="saved-scripts-all"]').setValue(true)
    expect(w.get('[data-test="saved-scripts-remove-selected"]').text()).toBe('Remove 2')
    await w.get('[data-test="saved-scripts-remove-selected"]').trigger('click')
    useConfirm().handleCancel()
    await flushPromises()
    expect(scripts.remove).not.toHaveBeenCalled()
    await w.get('[data-test="saved-scripts-all"]').setValue(false)
    expect(w.find('[data-test="saved-scripts-remove-selected"]').exists()).toBe(false)
  })

  it('marks a script over an MCP read, and says in its own words why a gone one is gone', async () => {
    scripts.list.mockResolvedValue(answer([row({ id: 'm', source: 'nodeherder', read: 'devices', source_kind: 'mcp', gone: true, saved_at: '2026-12-21T09:00:00Z' }), row({ id: 'h' })]))
    const w = await mountList()
    const rows = w.findAll('[data-test="saved-script-row"]')
    expect(rows[0]!.text()).toContain('nodeherder · devices (MCP)')
    await rows[0]!.get('[data-test="saved-script-show"]').trigger('click')
    expect(rows[0]!.get('[data-test="saved-script-gone"]').text()).toContain('server')
    expect(rows[1]!.text()).not.toContain('(MCP)')
  })

  it('says how each last run went, in the core\'s words, and that a source is gone', async () => {
    scripts.list.mockResolvedValue(answer([row(), row({ id: 'b', problem: 'The data no longer has the shape the script was written for. Ask the assistant to rebuild this script.', last_run: '2026-12-18T10:00:00Z' }), row({ id: 'c', gone: true })]))
    const w = await mountList()
    expect(w.findAll('[data-test="saved-script-row"]')).toHaveLength(3)
    for (const b of w.findAll('[data-test="saved-script-show"]')) await b.trigger('click')
    expect(w.get('[data-test="saved-script-problem"]').text()).toContain('rebuild')
    expect(w.get('[data-test="saved-script-gone"]').text()).toContain('source')
  })

  it('says how many scripts are kept, and which panels show each', async () => {
    scripts.list.mockResolvedValue(answer([row({ panels: ['Garden', 'Home'], saved_at: '2026-12-21T09:00:00Z' }), row({ id: 'b' })]))
    const w = await mountList()
    expect(w.get('[data-test="saved-scripts-count"]').text()).toBe('2 of 12 saved · 1 on no panel')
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
    await choose(w, 'saved-script-panel-menu')
    await flushPromises()
    expect(scripts.panel).toHaveBeenCalledWith('sum')
    expect(w.get('[data-test="panel-draft-card"]').text()).toContain('Sum')
  })

  it('says why a script cannot be drawn and leaves the row as it was', async () => {
    scripts.list.mockResolvedValue(answer([row()]))
    scripts.panel.mockRejectedValue(new Error('the script printed nothing a panel can draw'))
    const w = await mountList()
    await choose(w, 'saved-script-panel-menu')
    await flushPromises()
    expect(w.get('[data-test="saved-script-panel-error"]').text()).toContain('nothing a panel can draw')
    expect(w.find('[data-test="panel-draft-card"]').exists()).toBe(false)
  })

  it('removes one script after the question, says what went with it, then reads the list again', async () => {
    scripts.list.mockResolvedValueOnce(answer([row()])).mockResolvedValue(answer([]))
    scripts.remove.mockResolvedValue({ scripts: ['sum'], panels: [] })
    const w = await mountList()
    await choose(w, 'saved-script-remove')
    expect(scripts.remove).not.toHaveBeenCalled()
    expect(useConfirm().isOpen.value).toBe(true)
    const before = useAgentsRefresh().tick.value
    useConfirm().handleConfirm()
    await flushPromises()
    expect(scripts.remove).toHaveBeenCalledWith(['sum'])
    expect(w.find('[data-test="saved-scripts"]').exists()).toBe(false)
    // The Panels list and Recent changes read themselves again off the same signal, so a removed panel is not left listed.
    expect(useAgentsRefresh().tick.value).toBeGreaterThan(before)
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
    expect(w.get('[data-test="saved-script-off"]').text()).toBe('switched off')
    await w.get('[data-test="saved-script-menu"]').trigger('click')
    expect(w.get('[data-test="saved-script-toggle"]').text()).toBe('Switch on')
    expect(w.get('[data-test="saved-script-panel-menu"]').attributes('disabled')).toBeDefined()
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

  const started = { build: 'b9', title: 'Sum', request: 'sum the values', source: 'router', read: 'summary', replaces: 'sum' }

  it('Change asks what should change and builds it from the script itself, followed on its row and kept over a reload', async () => {
    scripts.list.mockResolvedValue(answer([row()]))
    scripts.change.mockResolvedValue(started)
    scripts.build.mockResolvedValue({ id: 'b9', state: 'building', expires_in_seconds: 0 })
    const w = await mountList()
    await w.get('[data-test="saved-script-change"]').trigger('click')
    expect(w.get('[data-test="saved-script-change-build"]').attributes('disabled'), 'nothing to build yet').toBeDefined()
    await w.get('[data-test="saved-script-change-words"]').setValue('  count them too ')
    await w.get('[data-test="saved-script-change-form"]').trigger('submit')
    await flushPromises()
    expect(scripts.change).toHaveBeenCalledExactlyOnceWith('sum', 'count them too')
    expect(w.find('[data-test="saved-script-change-form"]').exists()).toBe(false)
    expect(w.find('[data-test="script-draft-card"]').exists()).toBe(true)
    expect(w.get('[data-test="saved-script-change"]').attributes('disabled'), 'one change of a script at a time').toBeDefined()
    w.unmount()
    expect((await mountList()).find('[data-test="script-draft-card"]').exists()).toBe(true)
  })

  it.each([['replaced', 'sum', true], ['added', 'sum_2', false]] as const)('a change that was %s says that, and never the other', async (event, id, replaced) => {
    scripts.list.mockResolvedValue(answer([row()]))
    scripts.build.mockResolvedValue({ id: 'b9', state: 'building' })
    localStorage.setItem('admin-ui:agents.scripts.changes', JSON.stringify({ version: 1, data: { sum: { ...started, key: 'k', conversationId: '', workspace_id: '' } } }))
    const w = await mountList()
    w.getComponent(ScriptDraftCard).vm.$emit(event as 'added', id)
    await flushPromises()
    expect(w.getComponent(ScriptDraftCard).props('card')).toMatchObject({ added: true, replaced, scriptId: id })
  })

  it('a change that did not start says why and keeps the words', async () => {
    scripts.list.mockResolvedValue(answer([row()]))
    scripts.change.mockRejectedValue(new Error('another build is running'))
    const w = await mountList()
    await w.get('[data-test="saved-script-change"]').trigger('click')
    await w.get('[data-test="saved-script-change-words"]').setValue('count them too')
    await w.get('[data-test="saved-script-change-form"]').trigger('submit')
    await flushPromises()
    expect(w.get('[data-test="saved-script-panel-error"]').text()).toContain('another build is running')
    expect((w.get('[data-test="saved-script-change-words"]').element as HTMLTextAreaElement).value).toBe('count them too')
  })

  it('a kept change that is damaged in the browser is left out', async () => {
    localStorage.setItem('admin-ui:agents.scripts.changes', JSON.stringify({ version: 1, data: { sum: { build: 7, request: 'x', replaces: 'sum' } } }))
    scripts.list.mockResolvedValue(answer([row()]))
    expect((await mountList()).find('[data-test="script-draft-card"]').exists()).toBe(false)
  })

  it('narrows by a chip and by a search, offers only the chips that have scripts, and never counts a hidden tick', async () => {
    scripts.list.mockResolvedValue(answer([row({ id: 'a', title: 'Alpha', panels: ['Garden'] }), row({ id: 'b', title: 'Beta', problem: 'x' }), row({ id: 'c', title: 'Gamma', panels: ['Home'] })]))
    const w = await mountList()
    const titles = () => w.findAll('[data-test="saved-script-title"]').map((x) => x.text())
    expect(w.get('[data-test="saved-scripts-chips"]').text()).not.toContain('Switched off')
    await select(w)
    await w.get('[data-test="saved-scripts-all"]').setValue(true)
    await w.get('[data-test="saved-scripts-search"] input').setValue('garden')
    expect(titles()).toEqual(['Alpha'])
    expect(w.get('[data-test="saved-scripts-remove-selected"]').text()).toBe('Remove 1')
    await w.get('[data-test="saved-scripts-search"] input').setValue('nothing like it')
    expect(w.find('[data-test="saved-scripts-none-match"]').exists()).toBe(true)
    await w.get('[data-test="saved-scripts-search"] input').setValue('')
    await w.findAll('[data-test="saved-scripts-chips"] button').find((b) => b.text() === 'Needs a look')!.trigger('click')
    expect(titles()).toEqual(['Beta'])
  })

  it('Build a script begins the sentence in the assistant beside the page, also from the empty page', async () => {
    scripts.list.mockResolvedValue(answer([]))
    const w = await mountList()
    await w.get('[data-test="scripts-build"]').trigger('click')
    expect(ask).toHaveBeenCalledExactlyOnceWith('Build a script that ')
  })

  it('does not offer a change for a script whose source is gone', async () => {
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

async function select(w: VueWrapper) {
  await w.get('[data-test="saved-scripts-select"]').trigger('click')
}

async function mountList() {
  const w = mount(SavedScripts, { global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}
