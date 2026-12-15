import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import DashboardCardInspector from '../../../components/dashboard/DashboardCardInspector.vue'
import type { DashboardCardDef } from '../../../types/dashboard'

const def: DashboardCardDef = { id: 'probe', source: 'network', title: 'Probe card', component: defineComponent({ template: '<div />' }), cols: 4, rows: 1, control: () => ({ name: 'network' }) }
const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div />' } }, { path: '/network', name: 'network', component: { template: '<div />' } }] })

function show(props: Partial<{ first: boolean; last: boolean; pinned: boolean; onHome: boolean; destinations: { value: string; label: string }[] }> = {}) {
  return mount(DashboardCardInspector, { props: { def, placement: { id: 'probe', cols: 4, rows: 1 }, first: false, last: false, inset: { left: 0, right: 0 }, where: 'main|0', destinations: [], pinned: false, onHome: false, ...props }, global: { plugins: [router] } })
}

describe('DashboardCardInspector', () => {
  it('emits height, order, pin and remove, and has no width control (a column sets the width)', async () => {
    const w = show()
    expect(w.find('[aria-label="Width of Probe card"]').exists()).toBe(false)
    await w.get('[aria-label="Height of Probe card"]').findAll('button').find((b) => b.text() === 'Tall')!.trigger('click')
    const moves = w.findAll('button[aria-label$="earlier"], button[aria-label$="later"]')
    await moves[0]!.trigger('click')
    await moves[1]!.trigger('click')
    await w.get('[data-test="card-pin"]').trigger('click')
    await w.get('[data-test="card-remove"]').trigger('click')
    expect(w.emitted('resize')).toEqual([[{ rows: 2 }]])
    expect(w.emitted('move')).toEqual([[-1], [1]])
    expect(w.emitted('pin')).toHaveLength(1)
    expect(w.emitted('remove')).toHaveLength(1)
  })

  it('disables moving past either end, and pinning a card Home already has; Home has no pin', () => {
    expect(show({ first: true }).get('button[aria-label^="Move Probe card earlier"]').attributes('disabled')).toBeDefined()
    expect(show({ last: true }).get('button[aria-label^="Move Probe card later"]').attributes('disabled')).toBeDefined()
    const pinned = show({ pinned: true }).get('[data-test="card-pin"]')
    expect(pinned.text()).toBe('On Home')
    expect(pinned.attributes('disabled')).toBeDefined()
    expect(show({ onHome: true }).find('[data-test="card-pin"]').exists()).toBe(false)
  })

  it('offers a Move to list of the places a card can go, and says where the card is now', async () => {
    const destinations = [{ value: 'main|0', label: 'Main · column 1' }, { value: 'main|1', label: 'Main · column 2' }]
    const w = show({ destinations })
    const select = w.get('[data-test="card-move-to"]')
    expect((select.element as HTMLSelectElement).value).toBe('main|0')
    await select.setValue('main|1')
    expect(w.emitted('move-to')).toEqual([['main', 1]])
    expect(show({ destinations: destinations.slice(0, 1) }).find('[data-test="card-move-to"]').exists()).toBe(false)
  })

  it('closes with Done and with Escape', async () => {
    const w = show()
    await w.get('[data-test="inspector-done"]').trigger('click')
    await w.get('[data-test="card-inspector"]').trigger('keydown', { key: 'Escape' })
    expect(w.emitted('close')).toHaveLength(2)
  })
})
