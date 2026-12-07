import { describe, expect, it } from 'vitest'
import { RouterLinkStub, mount } from '@vue/test-utils'
import NewsroomEditionWeather from '../../../components/newsroom/NewsroomEditionWeather.vue'

const mountW = (weather: object) => mount(NewsroomEditionWeather, { props: { weather: weather as never }, global: { stubs: { RouterLink: RouterLinkStub } } })
const hour = (over: object = {}) => ({ time: '2026-11-29T09:00:00Z', condition: 'rain', has_temperature: true, temperature: 7.6, has_rain_chance: true, rain_chance: 60, ...over })

describe('NewsroomEditionWeather', () => {
  it('lists the hours with words, a rounded temperature and the rain chance, as text', () => {
    const w = mountW({ view: { place: '<b>Leeds</b>', attribution: 'Weather data by Open-Meteo', hours: [hour(), hour({ time: '2026-11-29T10:00:00Z', condition: 'clear', has_rain_chance: false })] } })
    const rows = w.findAll('[data-test="weather-hour"]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.text()).toContain('Rain')
    expect(rows[0]!.text()).toContain('8°')
    expect(rows[0]!.text()).toContain('60% rain')
    expect(rows[1]!.text()).toContain('Clear')
    expect(rows[1]!.text()).not.toContain('rain')
    expect(w.get('[data-test="weather-place"]').text()).toBe('<b>Leeds</b>')
    expect(w.find('b').exists()).toBe(false)
    expect(w.get('[data-test="weather-attribution"]').text()).toContain('Open-Meteo')
  })

  it('leaves out a value the service did not give instead of showing zero', () => {
    const w = mountW({ view: { place: 'x', attribution: '', hours: [hour({ has_temperature: false, temperature: 0, condition: 'mystery' })] } })
    expect(w.get('[data-test="weather-hour"]').text()).not.toContain('0°')
    expect(w.get('[data-test="weather-hour"]').text()).toContain('Not known')
  })

  it('says gently that it could not be read, with a link to the weather service and to the brief settings, never as fine weather', () => {
    const down = mountW({ unavailable: true })
    expect(down.get('[data-test="weather-unavailable"]').text()).toContain('could not be read')
    expect(down.find('[data-test="weather-hour"]').exists()).toBe(false)
    const links = down.findAllComponents(RouterLinkStub)
    expect(links).toHaveLength(2)
    expect(links[0]!.props('to')).toMatchObject({ name: 'settings', params: { section: 'weather' } })
    expect(links[1]!.props('to')).toMatchObject({ query: { kind: 'brief' } })
  })

  it('is a band: the first hour large with its scene, then a slot with art for every hour', () => {
    const w = mountW({ view: { place: 'Leeds', attribution: '', hours: [hour(), hour({ time: '2026-11-29T10:00:00Z', condition: 'clear' })] } })
    expect(w.get('[data-test="weather-now"]').find('svg[data-scene="rain"]').exists()).toBe(true)
    expect(w.findAll('[data-test="weather-hour"]')[1]!.find('svg[data-scene="clear"]').exists()).toBe(true)
  })

  it('draws the moon for an hour the service says is dark, in the large scene and in its slot, and the sun for the others', () => {
    const w = mountW({ view: { place: 'Leeds', attribution: '', hours: [hour({ condition: 'clear', night: true }), hour({ time: '2026-11-29T10:00:00Z', condition: 'clear' })] } })
    expect(w.get('[data-test="weather-now"]').find('[data-test="moon"]').exists()).toBe(true)
    expect(w.findAll('[data-test="weather-hour"]')[0]!.find('[data-test="moon"]').exists()).toBe(true)
    expect(w.findAll('[data-test="weather-hour"]')[1]!.find('[data-test="moon"]').exists()).toBe(false)
    expect(w.findAll('[data-test="weather-hour"]')[1]!.find('circle').exists()).toBe(true)
  })

  it('keeps the full place in a title so a phone can cut the label line short', () => {
    const w = mountW({ view: { place: 'Sheffield, England, United Kingdom', attribution: '', hours: [hour()] } })
    expect(w.get('[data-test="weather-place"]').attributes('title')).toBe('Sheffield, England, United Kingdom')
  })

  it('marks an old forecast', () => {
    expect(mountW({ view: { place: 'x', attribution: '', stale: true, age_minutes: 95, hours: [hour()] } }).get('[data-test="weather-old"]').text()).toContain('95 minutes')
  })
})
