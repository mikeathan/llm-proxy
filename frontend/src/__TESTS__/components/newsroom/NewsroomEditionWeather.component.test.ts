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
    expect(w.get('[data-test="weather-hour"]').text()).toContain('No reading')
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

  it('says the hours in a sentence and draws them over one horizon with what each hour brings', () => {
    const w = mountW({ view: { place: 'Leeds', attribution: '', hours: [hour(), hour({ time: '2026-11-29T10:00:00Z', condition: 'clear', rain_chance: 0 })] } })
    const sky = w.get('[data-test="weather-sky"]')
    expect(sky.find('[data-test="cloud"]').exists()).toBe(true)
    expect(sky.findAll('[data-test="weather-column"]')).toHaveLength(2)
    expect(sky.findAll('[data-test="horizon"]')).toHaveLength(1)
    expect(sky.get('[data-test="weather-column"]').text()).toContain('60%')
    expect(w.text()).toContain('Rain until')
  })

  it('draws the moon only when an hour is dark', () => {
    const at = (night: boolean) => mountW({ view: { place: 'Leeds', attribution: '', hours: [hour({ condition: 'clear', night })] } }).find('[data-test="moon"]').exists()
    expect(at(true)).toBe(true)
    expect(at(false)).toBe(false)
  })

  it('draws the first hour large beside the sentence, with a dark sky after sunset whatever the service flag says', () => {
    const days = [{ date: '2026-11-29', condition: 'showers', sunrise: '2026-11-29T07:40:00Z', sunset: '2026-11-29T15:55:00Z' }]
    const w = mountW({ view: { place: 'Leeds', attribution: '', days, hours: [hour({ time: '2026-11-29T20:00:00Z', condition: 'showers' })] } })
    const now = w.get('[data-test="weather-now"]')
    expect(now.find('[data-test="moon"]').exists()).toBe(true)
    expect(now.find('[data-test="sun"]').exists()).toBe(false)
  })

  it('shows the whole place, which wraps on a phone and is never cut', () => {
    const w = mountW({ view: { place: 'Sheffield, England, United Kingdom', attribution: '', hours: [hour()] } })
    expect(w.get('[data-test="weather-place"]').text()).toBe('Sheffield, England, United Kingdom')
  })

  it('marks an old forecast', () => {
    expect(mountW({ view: { place: 'x', attribution: '', stale: true, age_minutes: 95, hours: [hour()] } }).get('[data-test="weather-old"]').text()).toContain('95 minutes')
  })

  it('keeps the full forecast folded away on a phone until it is asked for', async () => {
    const w = mountW({ view: { place: 'Leeds', attribution: 'Weather data by Open-Meteo', hours: [hour()] } })
    const full = w.get('[data-test="weather-full"]')
    const toggle = w.get('[data-test="weather-toggle"]')
    expect(full.classes()).toContain('max-sm:hidden')
    expect(full.find('[data-test="weather-sky"]').exists()).toBe(true)
    expect(full.find('[data-test="weather-attribution"]').exists()).toBe(false)
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.attributes('aria-controls')).toBe(full.attributes('id'))
    await toggle.trigger('click')
    expect(full.classes()).not.toContain('max-sm:hidden')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(toggle.attributes('aria-label')).toBe('Hide forecast')
  })

  it('offers nothing to open when there are no hours or facts', () => {
    expect(mountW({ view: { place: 'x', attribution: '', hours: [] } }).find('[data-test="weather-toggle"]').exists()).toBe(false)
  })
})
