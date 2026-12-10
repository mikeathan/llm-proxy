import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { AdminApiService } from '../../../services/admin/adminService'
import { HttpError } from '../../../services/httpClient'
import type { ConnectorConfig } from '../../../types/admin'

vi.mock('../../../services/admin/adminService', () => ({
  AdminApiService: { createConnectorWebhook: vi.fn(), verifyConnectorWebhook: vi.fn(), deleteConnectorWebhook: vi.fn() },
}))
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm: vi.fn() }) }))

import WebhookPanel from '../../../components/settings/WebhookPanel.vue'

enableAutoUnmount(afterEach)

const CFG: ConnectorConfig = { type: 'telegram', enabled: true, settings: {}, secret_ref: 'tg' }

function mountPanel() {
  const saveError = ref('')
  const w = mount(WebhookPanel, {
    props: { name: 'tg', cfg: CFG },
    global: { provide: { connectors: ref({ tg: CFG }), saveError }, stubs: { Icon: true } },
  })
  return { w, saveError }
}

async function register(w: ReturnType<typeof mountPanel>['w'], host: string) {
  await w.find('input').setValue(host)
  await w.findAll('button').find((b) => /register/i.test(b.text()) && !/unregister/i.test(b.text()))!.trigger('click')
  await flushPromises()
}

describe('WebhookPanel problems', () => {
  beforeEach(() => vi.clearAllMocks())

  it('explains a LAN address in plain words without calling the server', async () => {
    const { w, saveError } = mountPanel()
    await register(w, 'https://192.168.1.5')
    expect(w.find('[role=alert]').text()).toMatch(/not reachable from the internet/i)
    expect(AdminApiService.createConnectorWebhook).not.toHaveBeenCalled()
    expect(saveError.value).toBe('')
  })

  it('explains a Telegram refusal by its code and keeps the raw text under Details', async () => {
    vi.mocked(AdminApiService.createConnectorWebhook).mockRejectedValue(new HttpError('telegram rejected', '', 502, 'tls', 'bad certificate'))
    const { w } = mountPanel()
    await register(w, 'bot.example.com')
    expect(w.find('[role=alert]').text()).toMatch(/secure connection was refused/i)
    expect(w.find('[role=alert] details').text()).toContain('bad certificate')
  })

  it('shows the tunnel guide with this page\'s port in the commands', () => {
    const { w } = mountPanel()
    const guide = w.find('[data-testid=tunnel-guide]')
    expect(guide.text()).toContain('Cloudflare Tunnel')
    expect(guide.text()).toContain('Tailscale Funnel')
    expect(guide.text()).toMatch(/localhost:\d+/)
  })

  it('tells a webhook registered before approval buttons to register again', async () => {
    vi.mocked(AdminApiService.verifyConnectorWebhook).mockResolvedValue({ url: 'https://a.example.com/x', pending_updates: 0, allowed_updates: ['message'] })
    const { w } = mountPanel()
    await w.findAll('button').find((b) => /verify/i.test(b.text()))!.trigger('click')
    await flushPromises()
    expect(w.text()).toMatch(/register again so telegram sends button presses/i)
  })

  it('dates the failure Telegram last reported so an old one is not read as current', async () => {
    vi.mocked(AdminApiService.verifyConnectorWebhook).mockResolvedValue({
      url: 'https://a.example.com/x', pending_updates: 0, last_error: 'Connection timed out', error_code: 'timeout', last_error_date: 1700000000,
    })
    const { w } = mountPanel()
    await w.findAll('button').find((b) => /verify/i.test(b.text()))!.trigger('click')
    await flushPromises()
    expect(w.find('[role=alert]').text()).toMatch(/last failed delivery: .*2023/)
  })

  it('registers, and says so when only the command menu could not be set', async () => {
    vi.mocked(AdminApiService.createConnectorWebhook).mockResolvedValue({ status: 'ok', url: 'https://bot.example.com/api/v1/webhooks/tg', menu_warning: 'The webhook is registered, but Telegram\'s command menu could not be set: boom' })
    vi.mocked(AdminApiService.verifyConnectorWebhook).mockResolvedValue({ url: 'https://bot.example.com/api/v1/webhooks/tg', pending_updates: 0 })
    const { w } = mountPanel()
    await register(w, 'bot.example.com')
    expect(w.text()).toMatch(/command menu could not be set/i)
    expect(w.text()).toMatch(/webhook created/i)
  })
})
