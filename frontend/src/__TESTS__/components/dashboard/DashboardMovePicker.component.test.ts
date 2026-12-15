import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import DashboardMovePicker from '../../../components/dashboard/DashboardMovePicker.vue'
import type { MovePickerSection } from '../../../types/dashboard'

const sections: MovePickerSection[] = [
  { id: 'out', name: 'Outside', columns: [{ width: 4, titles: ['Garden', 'Fuel'] }, { width: 8, titles: ['Weather'] }] },
  { id: 'day', name: '', columns: [{ width: 12, titles: [] }] },
]
const show = (where = 'out|0') => mount(DashboardMovePicker, { attachTo: document.body, props: { title: 'Garden', sections, where } })

describe('DashboardMovePicker', () => {
  it('draws every section and column at its width, with the cards in it, and marks the current slot', () => {
    const w = show()
    expect(w.findAll('[data-slot]').map((b) => b.attributes('data-slot'))).toEqual(['out|0', 'out|1', 'day|0'])
    expect(w.get('[data-slot="out|0"]').attributes('aria-label')).toBe('Outside, column 1 (Garden, Fuel)')
    expect(w.get('[data-slot="out|1"]').attributes('aria-label')).toBe('Outside, column 2 (Weather)')
    expect(w.get('[data-slot="day|0"]').attributes('aria-label')).toBe('Section 2 (Empty)')
    expect(w.get('[data-slot="out|0"]').attributes('aria-current')).toBe('true')
    expect(w.get('[data-slot="out|1"]').attributes('aria-current')).toBeUndefined()
    expect(w.get('.move-picker__row').attributes('style')).toContain('4fr 8fr')
    w.unmount()
  })

  it('puts focus on the current slot, and the arrow keys step through the slots in reading order', async () => {
    const w = show('out|1')
    await new Promise((r) => setTimeout(r))
    expect(document.activeElement).toBe(w.get('[data-slot="out|1"]').element)
    await w.get('[role="dialog"]').trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement).toBe(w.get('[data-slot="day|0"]').element)
    await w.get('[role="dialog"]').trigger('keydown', { key: 'ArrowRight' })
    expect(document.activeElement).toBe(w.get('[data-slot="out|0"]').element)
    await w.get('[role="dialog"]').trigger('keydown', { key: 'ArrowLeft' })
    expect(document.activeElement).toBe(w.get('[data-slot="day|0"]').element)
    w.unmount()
  })

  it('keeps Tab inside the dialog', async () => {
    const w = show('day|0')
    await new Promise((r) => setTimeout(r))
    await w.get('[role="dialog"]').trigger('keydown', { key: 'Tab' })
    expect(document.activeElement).toBe(w.get('[data-picker-close]').element)
    await w.get('[role="dialog"]').trigger('keydown', { key: 'Tab' })
    expect(document.activeElement).toBe(w.get('[data-slot="out|0"]').element)
    w.unmount()
  })

  it('says which slot was picked, and closes on the backdrop and on Escape', async () => {
    const w = show()
    await w.get('[data-slot="out|1"]').trigger('click')
    expect(w.emitted('pick')).toEqual([['out', 1]])
    await w.get('.move-picker__backdrop').trigger('click')
    await w.get('[role="dialog"]').trigger('keydown', { key: 'Escape' })
    expect(w.emitted('close')).toHaveLength(2)
    w.unmount()
  })
})
