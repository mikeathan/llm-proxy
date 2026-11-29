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

  it('says not set up with a way to fix it, and unreadable without one, never as fine weather', () => {
    const none = mountW({ not_set_up: true })
    expect(none.get('[data-test="weather-not-set-up"]').text()).toContain('not set up')
    expect(none.getComponent(RouterLinkStub).props('to')).toMatchObject({ name: 'settings', params: { section: 'weather' } })
    expect(none.find('[data-test="weather-hour"]').exists()).toBe(false)
    const down = mountW({ unavailable: true })
    expect(down.get('[data-test="weather-unavailable"]').text()).toContain('could not be read')
    expect(down.find('[data-test="weather-not-set-up"]').exists()).toBe(false)
  })

  it('marks an old forecast', () => {
    expect(mountW({ view: { place: 'x', attribution: '', stale: true, age_minutes: 95, hours: [hour()] } }).get('[data-test="weather-old"]').text()).toContain('95 minutes')
  })
})
