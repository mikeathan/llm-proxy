import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import PanelChart from '../../../components/panels/PanelChart.vue'
import { DASHBOARD_CARD_SIZE } from '../../../constants/dashboard'
import type { PieceView } from '../../../types/panels'

const temp: PieceView = { kind: 'chart', title: 'Next 8 hours - temperature', unit: '°C', points: [
  { x: '2026-12-15T17:00:00Z', y: 13.4 }, { x: '2026-12-15T20:00:00Z', y: 12.3 }, { x: '2026-12-16T00:00:00Z', y: 11.16 },
] }

describe('PanelChart', () => {
  it('draws rounded y ticks with the unit, time labels, and the line over a light area', () => {
    const w = mount(PanelChart, { props: { piece: temp } })
    expect(w.findAll('[data-test="chart-tick"]').map((t) => t.text())).toEqual(['10 °C', '12 °C', '14 °C'])
    expect(w.findAll('[data-test="chart-x-label"]')).toHaveLength(3)
    expect(w.find('polyline').exists()).toBe(true)
    expect(w.find('polygon').exists()).toBe(true)
  })

  it('does not repeat the last value as a headline over the chart', () => {
    const w = mount(PanelChart, { props: { piece: temp } })
    expect(w.find('[data-test="chart-summary"]').exists()).toBe(false)
    expect(w.text()).not.toContain('11.16')
  })

  it('puts the end dot in the plot box at the last point, as shares of that box', () => {
    const w = mount(PanelChart, { props: { piece: temp } })
    const style = w.get('[data-test="chart-last"]').attributes('style')!
    expect(style).toContain('left: 100%')
    expect(style).toContain('top: 71') // 11.16 on a 10 to 14 axis: 1 - 1.16/4 = 0.71
    expect(w.get('[data-test="chart-plot"]').element.contains(w.get('[data-test="chart-last"]').element)).toBe(true)
  })

  it('shows the time and value of a point on keyboard focus, and steps with the arrow keys', async () => {
    const w = mount(PanelChart, { props: { piece: temp } })
    const plot = w.get('[data-test="chart-plot"]')
    expect(w.find('[data-test="chart-tip"]').exists()).toBe(false)
    await plot.trigger('focus')
    expect(w.get('[data-test="chart-tip"]').text()).toContain('11.16 °C')
    await plot.trigger('keydown', { key: 'ArrowLeft' })
    expect(w.get('[data-test="chart-tip"]').text()).toContain('12.3 °C')
    await plot.trigger('keydown', { key: 'Home' })
    expect(w.get('[data-test="chart-tip"]').text()).toContain('13.4 °C')
    await plot.trigger('keydown', { key: 'Escape' })
    expect(w.find('[data-test="chart-tip"]').exists()).toBe(false)
  })

  it('names the whole series for a screen reader, and the point in focus as it moves', async () => {
    const w = mount(PanelChart, { props: { piece: temp } })
    expect(w.get('[data-test="chart-plot"]').attributes('aria-label')).toContain('3 points')
    await w.get('[data-test="chart-plot"]').trigger('focus')
    expect(w.get('[data-test="chart-live"]').text()).toContain('11.16 °C')
  })

  it('says the value of a single point, and nothing is drawn for none', () => {
    const one = mount(PanelChart, { props: { piece: { kind: 'chart', title: 'T', unit: 'W', points: [{ x: 'a', y: 7 }] } } })
    expect(one.get('[data-test="chart-single"]').text()).toContain('7')
    expect(one.find('polyline').exists()).toBe(false)
    expect(mount(PanelChart, { props: { piece: { kind: 'chart', title: 'T', points: [] } } }).text()).toContain('Nothing to show')
  })

  it('is shorter in a small card', () => {
    const w = mount(PanelChart, { props: { piece: temp }, global: { provide: { [DASHBOARD_CARD_SIZE as symbol]: ref('xs') } } })
    expect(w.get('[data-test="chart-plot"]').classes()).toContain('h-20')
  })
})
