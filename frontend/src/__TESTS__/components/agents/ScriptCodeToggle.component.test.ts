import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const list = vi.hoisted(() => vi.fn())
vi.mock('../../../services/agents/scriptsService', () => ({ ScriptsService: { list } }))
import ScriptCodeToggle from '../../../components/agents/ScriptCodeToggle.vue'

const script = (tool: string, code: string) => ({ id: tool, title: tool, request: 'r', source: 's', read: 'x', code, tool })

describe('ScriptCodeToggle', () => {
  it('shows the code of the matching saved script only when asked', async () => {
    list.mockResolvedValue({ enabled: true, scripts: [script('script_a', 'print(1)'), script('script_b', 'print(2)')] })
    const w = mount(ScriptCodeToggle, { props: { match: (s: { tool: string }) => s.tool === 'script_a' } })
    await flushPromises()
    expect(w.find('[data-test="script-code-text"]').exists()).toBe(false)
    await w.get('[data-test="script-code-toggle"]').trigger('click')
    const texts = w.findAll('[data-test="script-code-text"]')
    expect(texts).toHaveLength(1)
    expect(texts[0]!.text()).toBe('print(1)')
    // The code view, and only it, carries the copy icon.
    expect(w.find('[data-test="script-code-toggle"]').find('[aria-label="Copy the script"]').exists()).toBe(false)
    expect(w.findAll('[aria-label="Copy the script"]')).toHaveLength(1)
  })

  it('draws nothing when no saved script matches or the list cannot be read', async () => {
    list.mockResolvedValue({ enabled: true, scripts: [script('script_a', 'x')] })
    const none = mount(ScriptCodeToggle, { props: { match: () => false } })
    await flushPromises()
    expect(none.find('[data-test="script-code"]').exists()).toBe(false)
    list.mockRejectedValue(new Error('down'))
    const down = mount(ScriptCodeToggle, { props: { match: () => true } })
    await flushPromises()
    expect(down.find('[data-test="script-code"]').exists()).toBe(false)
  })
})
