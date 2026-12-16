import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, nextTick } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import DashboardCardInspector from '../../../components/dashboard/DashboardCardInspector.vue'
import type { DashboardCardDef, MovePickerSection } from '../../../types/dashboard'

const def: DashboardCardDef = { id: 'probe', source: 'network', title: 'Probe card', component: defineComponent({ template: '<div />' }), cols: 4, rows: 1, control: () => ({ name: 'network' }) }
const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div />' } }, { path: '/network', name: 'network', component: { template: '<div />' } }] })

function show(props: Partial<{ first: boolean; last: boolean; pinned: boolean; onHome: boolean; destinations: { value: string; label: string }[]; map: MovePickerSection[]; where: string }> = {}) {
  return mount(DashboardCardInspector, { props: { def, placement: { id: 'probe', cols: 4, rows: 1 }, first: false, last: false, inset: { left: 0, right: 0 }, where: 'main|0', destinations: [], map: [], pinned: false, onHome: false, ...props }, global: { plugins: [router] } })
}

function mountAttached(props: Record<string, unknown>) {
  return mount(DashboardCardInspector, { attachTo: document.body, props: { def, placement: { id: 'probe', cols: 4, rows: 1 }, first: false, last: false, inset: { left: 0, right: 0 }, where: 'main|0', destinations: [], map: [], pinned: false, onHome: false, ...props }, global: { plugins: [router] } })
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

  const map: MovePickerSection[] = [{ id: 'main', name: 'Outside', columns: [{ width: 6, titles: ['Probe card'] }, { width: 6, titles: ['Weather'] }] }, { id: 'day', name: '', columns: [{ width: 12, titles: [] }] }]
  const destinations = [{ value: 'main|0', label: 'Outside · column 1' }, { value: 'main|1', label: 'Outside · column 2' }, { value: 'day|0', label: 'Section 2' }]

  it('says where the card is now on one button, and opens the Move picker from it', async () => {
    const w = show({ destinations, map, where: 'main|0' })
    const button = w.get('[data-test="card-move-to"]')
    expect(button.text()).toContain('Outside · column 1')
    expect(w.find('[data-test="move-picker"]').exists()).toBe(false)
    await button.trigger('click')
    expect(w.find('[data-test="move-picker"]').exists()).toBe(true)
    expect(show({ destinations: destinations.slice(0, 1), map }).find('[data-test="card-move-to"]').exists()).toBe(false)
  })

  it('moves the card to the slot that is picked, closes the picker, and gives focus back to the button', async () => {
    const w = mountAttached({ destinations, map, where: 'main|0' })
    await w.get('[data-test="card-move-to"]').trigger('click')
    await w.get('[data-slot="day|0"]').trigger('click')
    expect(w.emitted('move-to')).toEqual([['day', 0]])
    await nextTick()
    await nextTick()
    expect(w.find('[data-test="move-picker"]').exists()).toBe(false)
    expect(document.activeElement).toBe(w.get('[data-test="card-move-to"]').element)
    w.unmount()
  })

  it('closes the picker with Escape and Cancel without moving, and Escape does not close the inspector', async () => {
    const w = show({ destinations, map })
    await w.get('[data-test="card-move-to"]').trigger('click')
    await w.get('[role="dialog"][aria-modal="true"]').trigger('keydown', { key: 'Escape' })
    expect(w.find('[data-test="move-picker"]').exists()).toBe(false)
    expect(w.emitted('close')).toBeUndefined()
    await w.get('[data-test="card-move-to"]').trigger('click')
    await w.get('[data-test="move-picker-close"]').trigger('click')
    expect(w.find('[data-test="move-picker"]').exists()).toBe(false)
    expect(w.emitted('move-to')).toBeUndefined()
  })

  it('closes with Done and with Escape', async () => {
    const w = show()
    await w.get('[data-test="inspector-done"]').trigger('click')
    await w.get('[data-test="card-inspector"]').trigger('keydown', { key: 'Escape' })
    expect(w.emitted('close')).toHaveLength(2)
  })
})
