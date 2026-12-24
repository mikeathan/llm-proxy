import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { RouterLinkStub, flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'

const service = vi.hoisted(() => ({ weather: vi.fn() }))
vi.mock('../../../services/admin/adminService', () => ({ AdminApiService: service }))

import WeatherCard from '../../../components/dashboard/cards/WeatherCard.vue'
import { DASHBOARD_CARD_SIZE } from '../../../constants/dashboard'
import { toSettings } from '../../../router/routes'
import type { DashboardCardSize } from '../../../types/dashboard'
import type { WeatherReading } from '../../../types/admin'

const hour = (h: number, over = {}) => ({ time: `2026-12-05T${String(h).padStart(2, '0')}:00:00Z`, condition: 'showers', temperature: 7, rain_chance: 60, ...over })
const reading = (over: Partial<WeatherReading> = {}): WeatherReading => ({
  state: 'ok', place: 'Cardiff, Wales', attribution: 'Open-Meteo',
  hours: [hour(8), hour(9, { condition: 'cloudy' }), hour(10)],
  days: [{ date: '2026-12-05', condition: 'cloudy', high: 9, low: 3 }, { date: '2026-12-06', condition: 'rain', high: 8, low: 0 }],
  ...over,
})
const mounted: { unmount(): void }[] = []
afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))
const mountCard = async (size: DashboardCardSize = 'lg') => {
  const w = mount(WeatherCard, { global: { stubs: { RouterLink: RouterLinkStub }, provide: { [DASHBOARD_CARD_SIZE as symbol]: ref(size) } } })
  mounted.push(w)
  await flushPromises()
  return w
}
beforeEach(() => {
  vi.clearAllMocks()
  service.weather.mockResolvedValue(reading())
})

describe('WeatherCard', () => {
  it('shows the next hour large with the outlook, the hours as a sky and the days after, with the source', async () => {
    const w = await mountCard()
    expect(w.get('[data-test="weather-card-place"]').text()).toBe('Cardiff, Wales')
    expect(w.get('[data-test="weather-card-now"]').text()).toContain('7°')
    expect(w.get('[data-test="weather-card-now"]').text()).toContain('Showers')
    expect(w.get('[data-test="weather-card-outlook"]').text()).not.toBe('')
    expect(w.get('[data-test="weather-sky"]').findAll('[data-test="weather-hour"]')).toHaveLength(3)
    expect(w.get('[data-test="weather-days"]').text()).toContain('8°')
    expect(w.get('[data-test="weather-card-attribution"]').text()).toBe('Open-Meteo')
  })

  it('draws the moon for the next hour when the service says it is dark', async () => {
    service.weather.mockResolvedValue(reading({ hours: [hour(22, { condition: 'clear', night: true })] }))
    const w = await mountCard()
    expect(w.get('[data-test="weather-sky"]').find('[data-test="moon"]').exists()).toBe(true)
  })

  it('leaves out what the size cannot hold, and never a value the service did not give', async () => {
    service.weather.mockResolvedValue(reading({ hours: [hour(8, { temperature: undefined, rain_chance: undefined })] }))
    const w = await mountCard('sm')
    expect(w.find('[data-test="weather-facts"]').exists()).toBe(false)
    expect((await mountCard('xs')).find('[data-test="weather-sky"]').exists()).toBe(false)
    expect(w.get('[data-test="weather-card-now"]').text()).not.toContain('0°')
    expect(w.get('[data-test="weather-card-now"]').text()).not.toContain('rain')
  })

  it('says how cold it feels only when that differs', async () => {
    service.weather.mockResolvedValue(reading({ hours: [hour(8, { feels_like: 3 })] }))
    expect((await mountCard()).get('[data-test="weather-card-feels"]').text()).toBe('feels like 3°')
    service.weather.mockResolvedValue(reading({ hours: [hour(8, { feels_like: 7 })] }))
    expect((await mountCard()).find('[data-test="weather-card-feels"]').exists()).toBe(false)
  })

  it('keeps a measured zero', async () => {
    service.weather.mockResolvedValue(reading({ hours: [hour(8, { temperature: 0 })] }))
    expect((await mountCard()).get('[data-test="weather-card-now"]').text()).toContain('0°')
  })

  it('says not set up with a link to set it up, never fine weather', async () => {
    service.weather.mockResolvedValue({ state: 'not_set_up', problem: 'Weather is not set up. Choose a place and a service in Settings, Weather.' })
    const w = await mountCard()
    expect(w.get('[data-test="weather-card-problem"]').text()).toContain('not set up')
    expect(w.get('[data-test="weather-card-fix"]').text()).toContain('Set up weather')
    expect(w.getComponent(RouterLinkStub).props('to')).toEqual(toSettings('weather'))
    expect(w.find('[data-test="weather-card-now"]').exists()).toBe(false)
  })

  it('tells a refused key from an unreachable service by words, and points at the service check', async () => {
    service.weather.mockResolvedValue({ state: 'key_refused', problem: 'The weather service refused the key. Check it in Settings, Weather.' })
    const w = await mountCard()
    expect(w.get('[data-test="weather-card-problem"]').text()).toContain('refused the key')
    expect(w.get('[data-test="weather-card-fix"]').text()).toContain('Check the weather service')
  })

  it('says how old the last good forecast is', async () => {
    service.weather.mockResolvedValue(reading({ stale: true, age_minutes: 95 }))
    expect((await mountCard()).get('[data-test="weather-card-old"]').text()).toBe('Last forecast, 95 minutes old')
  })

  it('says it could not ask, and asks again on request', async () => {
    service.weather.mockRejectedValueOnce(new Error('offline'))
    const w = await mountCard()
    expect(w.get('[data-test="weather-card-offline"]').text()).toContain('could not be asked for')
    await w.get('[data-test="weather-card-offline"] button').trigger('click')
    await flushPromises()
    expect(w.find('[data-test="weather-card-now"]').exists()).toBe(true)
  })
})
