import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import InfoTip from '../../../components/common/display/InfoTip.vue'
import Panel from '../../../components/common/layout/Panel.vue'
import { IN_DASHBOARD_CARD } from '../../../constants/dashboard'
import PageHeader from '../../../components/common/layout/PageHeader.vue'

const tip = () => mount(InfoTip, { props: { text: 'It keeps the last 3 days.' }, attachTo: document.body })

describe('InfoTip', () => {
  it('keeps its text hidden until asked, and opens and closes on a press (touch and keyboard)', async () => {
    const w = tip()
    expect(w.find('[data-test="info-tip-text"]').exists()).toBe(false)
    expect(w.get('button').attributes('aria-expanded')).toBe('false')
    await w.get('button').trigger('click')
    expect(w.get('[data-test="info-tip-text"]').text()).toBe('It keeps the last 3 days.')
    expect(w.get('button').attributes('aria-expanded')).toBe('true')
    await w.get('button').trigger('click')
    expect(w.find('[data-test="info-tip-text"]').exists()).toBe(false)
    w.unmount()
  })

  it('ties the open text to its button for a screen reader', async () => {
    const w = tip()
    await w.get('button').trigger('click')
    const textId = w.get('[role="tooltip"]').attributes('id')
    expect(textId).toBeTruthy()
    expect(w.get('button').attributes('aria-describedby')).toBe(textId)
    w.unmount()
  })

  it('opens on a mouse hover, but a touch does not open it on its own', async () => {
    const w = tip()
    await w.trigger('pointerenter', { pointerType: 'touch' })
    expect(w.find('[role="tooltip"]').exists()).toBe(false)
    await w.trigger('pointerenter', { pointerType: 'mouse' })
    expect(w.find('[role="tooltip"]').exists()).toBe(true)
    await w.trigger('pointerleave', { pointerType: 'mouse' })
    expect(w.find('[role="tooltip"]').exists()).toBe(false)
    w.unmount()
  })

  it('closes on Escape and on a press elsewhere, even when it was pinned open', async () => {
    const w = tip()
    await w.get('button').trigger('click')
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await w.vm.$nextTick()
    expect(w.find('[role="tooltip"]').exists()).toBe(false)
    await w.get('button').trigger('click')
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await w.vm.$nextTick()
    expect(w.find('[role="tooltip"]').exists()).toBe(false)
    w.unmount()
  })
})

describe('info on a Panel and a PageHeader', () => {
  it('puts the explanation behind an (i) beside the title, and draws none without one', () => {
    const withInfo = mount(Panel, { props: { title: 'What is stored', info: 'Everything it keeps.' }, slots: { default: 'body' } })
    expect(withInfo.find('[data-test="info-tip"]').exists()).toBe(true)
    expect(withInfo.get('[data-test="info-tip-button"]').attributes('aria-label')).toBe('About What is stored')
    expect(mount(Panel, { props: { title: 'Plain' }, slots: { default: 'body' } }).find('[data-test="info-tip"]').exists()).toBe(false)
    const inCard = mount(Panel, { props: { title: 'In a card', info: 'Explained.' }, slots: { default: 'body' }, global: { provide: { [IN_DASHBOARD_CARD as symbol]: true } } })
    expect(inCard.find('[data-test="panel-body"] [data-test="info-tip"]').exists()).toBe(true)
    expect(inCard.text()).not.toContain('Explained.')
    const header = mount(PageHeader, { props: { title: 'Settings', info: 'Global configuration.' } })
    expect(header.find('[data-test="info-tip"]').exists()).toBe(true)
    expect(header.get('h1').text()).toBe('Settings') // the explanation is beside the heading, never part of its name
  })
})
