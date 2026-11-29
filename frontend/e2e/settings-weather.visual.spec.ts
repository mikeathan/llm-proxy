import { expect, test } from '@playwright/test'
import { DEFAULT_CONFIG } from '../src/composables/models/useConfig'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Settings · Weather (Connectors): a service, its key when it needs one, one place picked from a search, and a Test that shows the next hours. The data is
// invented; the shapes are the server's.
const PROVIDERS = [
  { id: 'open_meteo', label: 'Open-Meteo', requires_key: false },
  { id: 'weatherapi', label: 'WeatherAPI.com', requires_key: true, key_help: 'weatherapi.com: sign up for a free key' },
  { id: 'met_office', label: 'Met Office', region: 'UK only', requires_key: true, key_help: 'datahub.metoffice.gov.uk: subscribe to Site Specific for a key' },
]
const config = (weather: Record<string, unknown>) => ({ ...DEFAULT_CONFIG, weather, weather_providers: PROVIDERS })
const HOURS = ['08:00', '09:00', '10:00', '11:00', '12:00', '13:00'].map((t, i) => ({
  time: '2026-11-28T' + t + ':00Z', condition: ['rain', 'rain', 'showers', 'cloudy', 'partly_cloudy', 'clear'][i], temperature: 9 + i * 0.7,
  precipitation_probability: i === 4 ? undefined : [80, 70, 50, 20, 10, 0][i], wind: 14 + i,
}))
const OK = { ok: true, place: 'Bristol, England, United Kingdom', timezone: 'Europe/London', hours: HOURS, days: [], attribution: 'Powered by Met Office data; places by Open-Meteo / GeoNames.', stale: false }

test('Weather is not set up until a service and a place are chosen, and it fits the screen', async ({ page }, testInfo) => {
  await mockAdminApi(page, { config: config({}) as typeof DEFAULT_CONFIG })
  await page.goto('settings/weather')
  await expect(page.locator('[data-test="weather-state"]')).toContainText('Not set up')
  await expect(page.getByRole('combobox', { name: 'Forecast service' })).toBeVisible()
  await expect(page.locator('[data-test="weather-query"]')).toBeVisible()
  await expect(page.locator('[data-test="weather-privacy"]')).toContainText("Open-Meteo's place search")
  await expectNoSidewaysScroll(page)
  await expect(page).toHaveScreenshot('settings-weather-empty.png', { fullPage: true })
  await lookAt(page, testInfo, 'weather-empty', true)
})

test('a keyed service with a place shows its stored key as a mask, and Test lists the next hours', async ({ page }, testInfo) => {
  await mockAdminApi(page, {
    config: config({ provider: 'met_office', place: { name: 'Bristol, England, United Kingdom', latitude: 51.5, longitude: -2.6 } }) as typeof DEFAULT_CONFIG,
    answers: { '/secrets/tools': { secret: 'abcd...wxyz' }, '/weather/test': OK },
  })
  await page.goto('settings/weather')
  await expect(page.locator('[data-test="weather-settings"] [data-test="key-mask"]')).toContainText('wxyz')
  await expect(page.locator('[data-test="weather-state"]')).toHaveText('Set up.')
  await page.locator('[data-test="weather-test"]').click()
  await expect(page.locator('[data-test="weather-result"]')).toContainText('The next 6 hours for Bristol')
  await expect(page.locator('[data-test="weather-result"]')).toContainText('Met Office data')
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') {
    for (const b of await page.locator('[data-test="weather-test"], [data-test="weather-change"], [data-test="key-replace"]').all()) {
      expect((await b.boundingBox())?.height).toBeGreaterThanOrEqual(44)
    }
  }
  await expect(page).toHaveScreenshot('settings-weather-ready.png', { fullPage: true })
  await lookAt(page, testInfo, 'weather-ready', true)
})

test('a refused key shows what went wrong and what to do', async ({ page }) => {
  await mockAdminApi(page, {
    config: config({ provider: 'weatherapi', place: { name: 'Bristol', latitude: 51.5, longitude: -2.6 } }) as typeof DEFAULT_CONFIG,
    answers: { '/secrets/tools': { secret: 'abcd...wxyz' }, '/weather/test': { ok: false, state: 'key_refused', problem: 'weather unavailable: the service refused the key (HTTP 401): it may be wrong, switched off or over its quota' } },
  })
  await page.goto('settings/weather')
  await page.locator('[data-test="weather-test"]').click()
  await expect(page.locator('[data-test="weather-problem"]')).toContainText('Replace it and save')
  await expectNoSidewaysScroll(page)
})
