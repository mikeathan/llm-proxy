import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import NewsroomWeatherArt from '../../../components/newsroom/NewsroomWeatherArt.vue'

const scene = (condition: string) => mount(NewsroomWeatherArt, { props: { condition } })

describe('NewsroomWeatherArt', () => {
  it('draws a sun for clear and none for rain', () => {
    expect(scene('clear').find('circle').exists()).toBe(true)
    expect(scene('rain').find('circle').exists()).toBe(false)
  })

  it('draws a cloud for every wet or grey condition', () => {
    for (const c of ['cloudy', 'fog', 'drizzle', 'rain', 'snow', 'thunderstorm']) expect(scene(c).find('path[transform]').exists(), c).toBe(true)
  })

  it('gives a word it has no scene for the horizon alone, never a sun', () => {
    const w = scene('mystery')
    expect(w.find('circle').exists()).toBe(false)
    expect(w.findAll('path')).toHaveLength(1)
  })

  it('draws a crescent moon instead of the sun after dark, for the conditions that show a sun by day', () => {
    for (const c of ['clear', 'partly_cloudy', 'showers']) {
      const w = mount(NewsroomWeatherArt, { props: { condition: c, night: true } })
      expect(w.find('[data-test="moon"]').exists(), c).toBe(true)
      expect(w.find('circle').exists(), c).toBe(false)
    }
    expect(scene('clear').find('[data-test="moon"]').exists()).toBe(false)
  })

  it('adds no moon to a scene that has no sun by day, and none to a word it has no scene for', () => {
    for (const c of ['cloudy', 'fog', 'drizzle', 'rain', 'snow', 'thunderstorm', 'mystery']) {
      expect(mount(NewsroomWeatherArt, { props: { condition: c, night: true } }).find('[data-test="moon"]').exists(), c).toBe(false)
    }
  })

  it('is decoration only', () => {
    expect(scene('clear').attributes('aria-hidden')).toBe('true')
  })
})
