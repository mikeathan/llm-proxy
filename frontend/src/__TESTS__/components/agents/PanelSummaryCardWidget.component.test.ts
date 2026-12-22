import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PanelSummaryCard from '../../../components/agents/PanelSummaryCard.vue'
import { useAskPanel } from '../../../composables/ui/useAskPanel'

const code = vi.hoisted(() => vi.fn())
vi.mock('../../../services/agents/widgetsService', () => ({ WidgetsService: { code } }))
const rename = vi.fn()

const panel = { id: 'calc', title: 'Calculator', every: 60, manual: true, pieces: [], widget: 'ab12' }
const mountCard = (compact: boolean) => mount(PanelSummaryCard, {
  props: { panel, view: null, atHome: true, busy: false, compact, rename },
  global: { stubs: { WidgetBody: { props: ['widget'], template: '<i data-test="body">{{ widget }}</i>' }, IdleNote: true, Icon: true, OverflowMenu: { props: ['items'], template: '<ul><li v-for="i in items" :key="i.id" :data-id="i.id" @click="$emit(\'select\', i.id)">{{ i.id }}</li></ul>' }, RouterLink: true } },
})

describe('PanelSummaryCard of a widget', () => {
  beforeEach(() => { useAskPanel().pending.value = '' })

  it.each([[true, 'panel-preview-toggle'], [false, 'panel-try-widget']])('never runs with the page, only on a press (compact %s)', async (compact, button) => {
    const w = mountCard(compact)
    expect(w.find('[data-test="body"]').exists()).toBe(false)
    await w.get(`[data-test="${button}"]`).trigger('click')
    expect(w.get('[data-test="body"]').text()).toBe('ab12')
    await w.get(`[data-test="${button}"]`).trigger('click')
    expect(w.find('[data-test="body"]').exists()).toBe(false)
  })

  it('says it is a widget and offers Change through the assistant, not the piece builder or a refresh', async () => {
    const w = mountCard(true)
    expect(w.get('[data-test="panel-origin"]').text()).toBe('widget')
    expect(w.find('[data-test="panel-edit"]').exists()).toBe(false)
    expect(w.findAll('li').map((li) => li.text())).toEqual(['rename', 'duplicate', 'code', 'remove'])
    await w.get('[data-test="panel-change-widget"]').trigger('click')
    expect(useAskPanel().pending.value).toContain('panel id calc')
  })

  it.each([true, false])('shows its code as text from the menu, and forgets it when the widget is changed (compact %s)', async (compact) => {
    code.mockResolvedValue({ id: 'ab12', code: '<b>hi</b>' })
    const w = mountCard(compact)
    expect(code).not.toHaveBeenCalledWith('ab13')
    await w.get('[data-id="code"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="panel-widget-code-text"]').text()).toBe('<b>hi</b>')
    await w.setProps({ panel: { ...panel, widget: 'ab13' } })
    expect(w.find('[data-test="panel-widget-code-text"]').exists()).toBe(false)
  })

  it('is renamed in place; a name that was not saved stays in the box', async () => {
    rename.mockResolvedValueOnce(false).mockResolvedValue(true)
    const w = mountCard(true)
    await w.get('[data-id="rename"]').trigger('click')
    await w.get('[data-test="panel-title-input"]').setValue(' Sums ')
    await w.get('[data-test="panel-rename-form"]').trigger('submit')
    await flushPromises()
    expect(rename).toHaveBeenCalledWith('Sums')
    expect(w.find('[data-test="panel-rename-form"]').exists()).toBe(true)
    await w.get('[data-test="panel-rename-form"]').trigger('submit')
    await flushPromises()
    expect(w.find('[data-test="panel-rename-form"]').exists()).toBe(false)
  })

  it('one with readings is refreshed and its calls listed, still changed through the assistant', async () => {
    const w = mountCard(true)
    await w.setProps({ panel: { ...panel, manual: false, pieces: [{ kind: 'number', title: 'CPU', tool: 'source__pc' }] } })
    expect(w.findAll('li').map((li) => li.text())).toEqual(['refresh', 'rename', 'duplicate', 'details', 'code', 'remove'])
    expect(w.find('[data-test="panel-every"]').exists()).toBe(true)
    expect(w.find('[data-test="panel-edit"]').exists()).toBe(false)
    expect(w.find('[data-test="panel-change-widget"]').exists()).toBe(true)
  })
})
