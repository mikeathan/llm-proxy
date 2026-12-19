import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SavedScripts from '../../../components/agents/SavedScripts.vue'

const scripts = vi.hoisted(() => ({ list: vi.fn(), build: vi.fn(), cancel: vi.fn(), save: vi.fn(), remove: vi.fn() }))
vi.mock('../../../services/agents/scriptsService', () => ({ ScriptsService: scripts }))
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

  it('removes only after a second press, then reads the list again', async () => {
    scripts.list.mockResolvedValueOnce(answer([row()])).mockResolvedValue(answer([]))
    scripts.remove.mockResolvedValue(undefined)
    const w = await mountList()
    await w.get('[data-test="saved-script-remove"]').trigger('click')
    expect(scripts.remove).not.toHaveBeenCalled()
    await w.get('[data-test="saved-script-confirm"]').trigger('click')
    await flushPromises()
    expect(scripts.remove).toHaveBeenCalledWith('sum')
    expect(w.find('[data-test="saved-scripts"]').exists()).toBe(false)
  })
})

async function mountList() {
  const w = mount(SavedScripts, { global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}
