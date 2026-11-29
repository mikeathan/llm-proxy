import { describe, it, expect, beforeEach, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import WeatherSettings from '../../../components/settings/WeatherSettings.vue'
import { AdminApiService } from '../../../services/admin/adminService'
import type { GlobalConfig, WeatherProviderInfo } from '../../../types/admin'

const confirm = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
vi.mock('../../../services/admin/adminService', () => ({
  AdminApiService: {
    fetchToolSecret: vi.fn(),
    saveToolSecret: vi.fn(),
    deleteToolSecret: vi.fn(),
    weatherSearch: vi.fn(),
    weatherTest: vi.fn(),
  },
}))

const PROVIDERS: WeatherProviderInfo[] = [
  { id: 'open_meteo', label: 'Open-Meteo', requires_key: false },
  { id: 'weatherapi', label: 'WeatherAPI.com', requires_key: true, key_help: 'weatherapi.com: sign up for a free key' },
  { id: 'met_office', label: 'Met Office', region: 'UK only', requires_key: true },
]

function baseConfig(overrides: Partial<GlobalConfig> = {}): GlobalConfig {
  return {
    providers: {},
    model_host: '127.0.0.1',
    idle_timeout_seconds: 0,
    guardrails: {
      global: { block_secrets: false, user_blocked_patterns: [] },
      terminal: { enabled: false, allowed_commands: [], timeout_seconds: 0, session_idle_timeout_seconds: 0, max_output_size_chars: 0 },
      search: { enabled: false, max_query_len: 0, blocked_sites: [] },
      communication: { enabled: false, require_review: false, max_messages_per_task: 0 },
      filesystem: { enabled: false, allowed_paths: [], read_only: false, max_file_size_kb: 0 },
      network: { enabled: false, allow_lan_access: false, allow_internet_access: false, max_fetch_size_kb: 0, timeout_seconds: 0 },
    },
    communication: { connectors: {} },
    search: {},
    search_providers: ['tavily', 'brave', 'serpapi'],
    agent_defaults: {
      max_steps: 25,
      context_budget: 8000,
      max_tokens: 2048,
      temperature: 0.1,
      reasoning_budget: 0,
      timeout_minutes: 30,
      tool_call_format: '',
      prefill: false,
      tool_timeout_seconds: 120,
      filesystem_tool_timeout_seconds: 30,
      max_plan_duration_minutes: 15,
      max_plan_steps: 50,
      guardrail_timeout_seconds: 5,
      guardrail_timeout_behavior: 'fail-open',
      guardrail_approval_timeout_seconds: 300,
      loop_strategy: '',
    },
    ...overrides,
  }
}


const makeConfig = (over: Partial<GlobalConfig> = {}): GlobalConfig => baseConfig({ weather: {}, weather_providers: PROVIDERS, ...over })

function mountWeather(config: GlobalConfig = makeConfig(), extra: Record<string, unknown> = {}) {
  const onUpdate = vi.fn()
  const onConfig = vi.fn()
  const onDirty = vi.fn()
  const w = mount(WeatherSettings, {
    props: { editConfig: config, 'onUpdate:editConfig': onUpdate, onUpdateConfig: onConfig, onDirtyChange: onDirty, ...extra },
  })
  return { w, onUpdate, onConfig, onDirty }
}

describe('WeatherSettings', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(AdminApiService.fetchToolSecret).mockResolvedValue('')
  })

  it('lists the services the server names, with the region beside a regional one', async () => {
    const { w } = mountWeather()
    await flushPromises()
    expect(w.findAll('[data-test="weather-service"] option').map((o) => o.text())).toEqual(['Choose a service', 'Open-Meteo', 'WeatherAPI.com', 'Met Office · UK only'])
  })

  it('says it is not set up until a service and a place are chosen, and asks for a key only for a service that needs one', async () => {
    const { w } = mountWeather()
    await flushPromises()
    expect(w.get('[data-test="weather-state"]').text()).toContain('Not set up')
    expect(w.find('[data-test="key-input"]').exists()).toBe(false)
    await w.setProps({ editConfig: makeConfig({ weather: { provider: 'open_meteo', place: { name: 'Bristol', latitude: 51.5, longitude: -2.6 } } }) })
    expect(w.get('[data-test="weather-state"]').text()).toBe('Set up.')
    expect(w.find('[data-test="key-input"]').exists()).toBe(false)
    await w.setProps({ editConfig: makeConfig({ weather: { provider: 'weatherapi', place: { name: 'Bristol', latitude: 51.5, longitude: -2.6 } } }) })
    await flushPromises()
    expect(w.get('[data-test="weather-state"]').text()).toContain('needs a key')
    expect(w.find('[data-test="key-input"]').exists()).toBe(true)
    expect(w.text()).toContain('weatherapi.com: sign up for a free key')
  })

  it('picks the service, keeping the place, and reports the new config', async () => {
    const { w, onUpdate } = mountWeather(makeConfig({ weather: { place: { name: 'Bristol', latitude: 51.5, longitude: -2.6 } } }))
    await flushPromises()
    await w.get('[data-test="weather-service"]').setValue('met_office')
    expect(onUpdate).toHaveBeenCalledOnce()
    expect(onUpdate.mock.calls[0]![0].weather).toEqual({ provider: 'met_office', place: { name: 'Bristol', latitude: 51.5, longitude: -2.6 } })
  })

  it('finds places for what was typed and sets the one picked, which is the only way a place is set', async () => {
    vi.mocked(AdminApiService.weatherSearch).mockResolvedValue([{ name: 'Cardiff, Wales, United Kingdom', latitude: 51.5, longitude: -3.2 }])
    const { w, onUpdate } = mountWeather()
    await flushPromises()
    expect(w.get('[data-test="weather-privacy"]').text()).toContain('Open-Meteo')
    await w.get('[data-test="weather-query"]').setValue('  Cardiff ')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(AdminApiService.weatherSearch).toHaveBeenCalledWith('Cardiff')
    await w.get('[data-test="weather-results"] button').trigger('click')
    expect(onUpdate.mock.calls[0]![0].weather.place).toEqual({ name: 'Cardiff, Wales, United Kingdom', latitude: 51.5, longitude: -3.2 })
  })

  it('says so when nothing matched, and when the search could not be reached', async () => {
    vi.mocked(AdminApiService.weatherSearch).mockResolvedValueOnce([])
    const { w } = mountWeather()
    await flushPromises()
    await w.get('[data-test="weather-query"]').setValue('Nowhereville')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(w.find('[data-test="weather-no-match"]').exists()).toBe(true)
    vi.mocked(AdminApiService.weatherSearch).mockRejectedValueOnce(new Error('down'))
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(w.get('[role="alert"]').text()).not.toBe('')
  })

  it('saves a typed key before the settings, and a key that cannot be stored stops the save', async () => {
    vi.mocked(AdminApiService.saveToolSecret).mockResolvedValue('abcd...wxyz')
    const { w, onConfig } = mountWeather(makeConfig({ weather: { provider: 'weatherapi', place: { name: 'Bristol', latitude: 51.5, longitude: -2.6 } } }))
    await flushPromises()
    await w.get('[data-test="key-input"]').setValue('  my-secret-key')
    const save = w.findAll('button').find((b) => b.text() === 'Save weather settings')!
    await save.trigger('click')
    await flushPromises()
    expect(AdminApiService.saveToolSecret).toHaveBeenCalledWith('weather', 'weatherapi', '  my-secret-key')
    expect(onConfig).toHaveBeenCalledOnce()
    // the stored key is shown as a mask, never as text
    expect(w.get('[data-test="key-mask"]').text()).toContain('wxyz')
    expect(w.find('[data-test="key-input"]').exists()).toBe(false)
  })

  it('does not save the settings when its key cannot be stored', async () => {
    vi.mocked(AdminApiService.saveToolSecret).mockRejectedValue(new Error('no'))
    const { w, onConfig } = mountWeather(makeConfig({ weather: { provider: 'weatherapi', place: { name: 'Bristol', latitude: 51.5, longitude: -2.6 } } }))
    await flushPromises()
    await w.get('[data-test="key-input"]').setValue('k')
    await w.findAll('button').find((b) => b.text() === 'Save weather settings')!.trigger('click')
    await flushPromises()
    expect(onConfig).not.toHaveBeenCalled()
    expect(w.get('[role="alert"]').text()).not.toBe('')
  })

  it('tests the saved setup and shows the next hours with the attribution', async () => {
    vi.mocked(AdminApiService.weatherTest).mockResolvedValue({
      ok: true, place: 'Bristol', timezone: 'Europe/London', stale: false, attribution: 'Weather data by Open-Meteo.com.',
      hours: [{ time: '2026-11-28T08:00:00Z', condition: 'rain', temperature: 9.6, precipitation_probability: 70 }, { time: '2026-11-28T09:00:00Z', condition: 'mystery', wind: 12 }], days: [],
    })
    const { w } = mountWeather(makeConfig({ weather: { provider: 'open_meteo', place: { name: 'Bristol', latitude: 51.5, longitude: -2.6 } } }))
    await flushPromises()
    await w.get('[data-test="weather-test"]').trigger('click')
    await flushPromises()
    const text = w.get('[data-test="weather-result"]').text()
    expect(text).toContain('The next 2 hours for Bristol')
    expect(text).toContain('08:00')
    expect(text).toContain('Rain')
    expect(text).toContain('10°')
    expect(text).toContain('70% rain')
    expect(text).toContain('No reading') // an unknown condition word is never invented
    expect(text).toContain('–') // a value the service did not give is a dash, never zero
    expect(text).toContain('Weather data by Open-Meteo.com.')
  })

  it('shows why a test failed, with what to do about it', async () => {
    vi.mocked(AdminApiService.weatherTest).mockResolvedValue({ ok: false, state: 'key_refused', problem: 'weather unavailable: the service refused the key (HTTP 401)' })
    const { w } = mountWeather(makeConfig({ weather: { provider: 'open_meteo', place: { name: 'Bristol', latitude: 51.5, longitude: -2.6 } } }))
    await flushPromises()
    await w.get('[data-test="weather-test"]').trigger('click')
    await flushPromises()
    const problem = w.get('[data-test="weather-problem"]').text()
    expect(problem).toContain('refused the key')
    expect(problem).toContain('Replace it and save')
  })

  it('will not test until what is on the screen is saved, because the test reads what is saved', async () => {
    const { w } = mountWeather(makeConfig(), { configDirty: true })
    await flushPromises()
    expect(w.get('[data-test="weather-test"]').attributes('disabled')).toBeDefined()
    expect(w.text()).toContain('Save your changes first')
  })
})
