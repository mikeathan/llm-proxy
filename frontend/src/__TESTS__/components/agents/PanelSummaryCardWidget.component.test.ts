import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PanelSummaryCard from '../../../components/agents/PanelSummaryCard.vue'
import { useAskPanel } from '../../../composables/ui/useAskPanel'

const panel = { id: 'calc', title: 'Calculator', every: 60, manual: true, pieces: [], widget: 'ab12' }
const mountCard = (compact: boolean) => mount(PanelSummaryCard, {
  props: { panel, view: null, atHome: true, busy: false, compact },
  global: { stubs: { WidgetBody: { props: ['widget'], template: '<i data-test="body">{{ widget }}</i>' }, IdleNote: true, Icon: true, OverflowMenu: { props: ['items'], template: '<ul><li v-for="i in items" :key="i.id">{{ i.id }}</li></ul>' }, RouterLink: true } },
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
    expect(w.findAll('li').map((li) => li.text())).toEqual(['duplicate', 'remove'])
    await w.get('[data-test="panel-change-widget"]').trigger('click')
    expect(useAskPanel().pending.value).toContain('panel id calc')
  })

  it('one with readings is refreshed and its calls listed, still changed through the assistant', async () => {
    const w = mountCard(true)
    await w.setProps({ panel: { ...panel, manual: false, pieces: [{ kind: 'number', title: 'CPU', tool: 'source__pc' }] } })
    expect(w.findAll('li').map((li) => li.text())).toEqual(['refresh', 'duplicate', 'details', 'remove'])
    expect(w.find('[data-test="panel-every"]').exists()).toBe(true)
    expect(w.find('[data-test="panel-edit"]').exists()).toBe(false)
    expect(w.find('[data-test="panel-change-widget"]').exists()).toBe(true)
  })
})
