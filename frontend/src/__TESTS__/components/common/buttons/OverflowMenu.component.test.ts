import { describe, it, expect, afterEach } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import OverflowMenu from '../../../../components/common/buttons/OverflowMenu.vue'
import type { OverflowMenuItem } from '../../../../types/ui'

let w: VueWrapper | null = null
afterEach(() => {
  w?.unmount()
  w = null
})
const ITEMS: OverflowMenuItem[] = [
  { id: 'read', label: 'Mark all read' },
  { id: 'off', label: 'Not now', disabled: true },
  { id: 'clear', label: 'Clear all', danger: true, separated: true, dataTest: 'clear-item' },
]
const show = (items = ITEMS) =>
  (w = mount(OverflowMenu, { props: { label: 'More for the feed', items, dataTest: 'feed-more' }, attachTo: document.body, global: { stubs: { Icon: true } } }))

describe('OverflowMenu', () => {
  it('is one ⋯ button named for what it holds, closed until pressed', async () => {
    const m = show()
    const button = m.get('[data-test="feed-more"]')
    expect(button.attributes('aria-label')).toBe('More for the feed')
    expect(button.attributes('aria-expanded')).toBe('false')
    expect(m.text()).not.toContain('Mark all read')
    await button.trigger('click')
    expect(button.attributes('aria-expanded')).toBe('true')
    expect(m.get('[role="dialog"]').attributes('aria-label')).toBe('More for the feed')
  })

  it('says which item was picked and closes', async () => {
    const m = show()
    await m.get('[data-test="feed-more"]').trigger('click')
    await m.get('[data-test="clear-item"]').trigger('click')
    expect(m.emitted('select')).toEqual([['clear']])
    expect(m.find('[role="dialog"]').exists()).toBe(false)
  })

  it('draws a disabled item that cannot be picked, a destructive one in the error colour, and a rule before a separated one', async () => {
    const m = show()
    await m.get('[data-test="feed-more"]').trigger('click')
    const buttons = m.findAll('[role="dialog"] button').filter((b) => b.text() !== '')
    const off = buttons.find((b) => b.text() === 'Not now')!
    expect(off.attributes('disabled')).toBeDefined()
    const clear = m.get('[data-test="clear-item"]')
    expect(clear.classes().join(' ')).toContain('text-state-error')
    expect(clear.element.parentElement?.className).toContain('border-t')
  })

  it('floating: draws on the page body, takes the focus, gives it back, and closes when the list under it scrolls', async () => {
    const m = (w = mount(OverflowMenu, { props: { label: 'Actions', items: ITEMS, dataTest: 'row-more', floating: true }, attachTo: document.body, global: { stubs: { Icon: true } } }))
    const button = m.get('[data-test="row-more"]')
    const panel = () => document.body.querySelector('[role="dialog"]')
    await button.trigger('click')
    await nextTick()
    expect(m.element.contains(panel())).toBe(false)
    expect(document.activeElement?.textContent).toContain('Mark all read')
    window.dispatchEvent(new Event('scroll'))
    await nextTick()
    expect(panel()).toBeNull()
    expect(document.activeElement).toBe(button.element)
  })

  it('draws nothing at all when no item applies', () => {
    expect(show([]).find('[data-test="feed-more"]').exists()).toBe(false)
  })
})
