import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const list = vi.hoisted(() => vi.fn())
vi.mock('../../../services/agents/scriptsService', () => ({ ScriptsService: { list } }))
import PanelSummaryCard from '../../../components/agents/PanelSummaryCard.vue'

const panel = (tool: string) => ({ id: 'p1', title: 'Stacks', every: 60, pieces: [{ kind: 'text', title: 'x', tool }] })
const mountCard = (tool: string, compact = false) =>
  mount(PanelSummaryCard, { props: { panel: panel(tool) as never, view: null, atHome: false, busy: false, compact, rename: vi.fn() }, global: { stubs: { PanelPieces: true, PanelSummaryActions: true, IdleNote: true, Icon: true } } })

describe('PanelSummaryCard script', () => {
  it('offers the script behind a script panel on the card, with a copy icon on the code', async () => {
    list.mockResolvedValue({ enabled: true, scripts: [{ id: 's', title: 't', request: 'r', source: 'a', read: 'b', code: 'print(1)', tool: 'script_a' }] })
    const w = mountCard('script_a')
    await flushPromises()
    await w.get('[data-test="script-code-toggle"]').trigger('click')
    expect(w.get('[data-test="script-code-text"]').text()).toBe('print(1)')
    expect(w.find('[aria-label="Copy the code"]').exists()).toBe(true)
  })

  it('offers nothing on a panel that reads no saved script', async () => {
    list.mockResolvedValue({ enabled: true, scripts: [{ id: 's', title: 't', request: 'r', source: 'a', read: 'b', code: 'x', tool: 'script_a' }] })
    const w = mountCard('weather')
    await flushPromises()
    expect(w.find('[data-test="script-code"]').exists()).toBe(false)
  })
})
