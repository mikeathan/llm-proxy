import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { AdminApiService } from '../../../services/admin/adminService'
import { AuthService } from '../../../services/auth/authService'
import { DEFAULT_CONFIG } from '../../../composables/models/useConfig'
import { fieldByLabel } from '../../helpers/fieldByLabel'
import type { ConnectorConfig, GlobalConfig } from '../../../types/admin'

vi.mock('../../../services/admin/adminService', () => ({
  AdminApiService: { fetchToolSecret: vi.fn(), saveToolSecret: vi.fn(), deleteToolSecret: vi.fn(), deleteConnectorWebhook: vi.fn(), testConnector: vi.fn() },
}))
vi.mock('../../../services/auth/authService', () => ({ AuthService: { exposure: vi.fn() } }))
const webhook = { verifyWebhook: vi.fn(), clearWebhookState: vi.fn() }
vi.mock('../../../composables/useWebhook', () => ({ useWebhook: () => webhook }))
const confirm = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
const toast = { success: vi.fn(), error: vi.fn() }
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

import CommunicationSettings from '../../../components/settings/CommunicationSettings.vue'

enableAutoUnmount(afterEach)
afterEach(() => { document.body.innerHTML = '' })

const EMAIL: ConnectorConfig = {
  type: 'email',
  enabled: true,
  settings: { host: 'smtp.example.com', port: '465', security: 'tls', username: 'robot@example.com', from: 'robot@example.com', to: 'owner@example.com' },
}

async function mountCommunication(connectors: Record<string, ConnectorConfig> = {}) {
  const onSave = vi.fn()
  const config: GlobalConfig = { ...structuredClone(DEFAULT_CONFIG), communication: { connectors } }
  const w = mount(CommunicationSettings, {
    props: { editConfig: config },
    attrs: {
      'onUpdate:editConfig': (c: GlobalConfig) => w.setProps({ editConfig: c }),
      onUpdateConfig: onSave,
    },
    attachTo: document.body,
    global: { stubs: { WebhookPanel: true, Icon: true } },
  })
  await flushPromises()
  const connectorsNow = () => (w.props('editConfig') as GlobalConfig).communication?.connectors ?? {}
  const button = (text: RegExp) => w.findAll('button').find((b) => text.test(b.text()) || text.test(b.attributes('aria-label') ?? '') || text.test(b.attributes('title') ?? ''))!
  return { w, onSave, connectorsNow, button }
}

async function openEmailForm(button: (t: RegExp) => { trigger: (e: string) => Promise<void> }, w: Awaited<ReturnType<typeof mountCommunication>>['w']) {
  await button(/add connector/i).trigger('click')
  await fieldByLabel(w, /^type$/i).setValue('email')
}

describe('CommunicationSettings · email connector', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(AdminApiService.fetchToolSecret).mockResolvedValue('')
    vi.mocked(AdminApiService.saveToolSecret).mockResolvedValue('***')
    vi.mocked(AdminApiService.deleteToolSecret).mockResolvedValue('')
    vi.mocked(AuthService.exposure).mockResolvedValue({ sandbox: { enabled: true, filesystem: 'landlock' } } as never)
    confirm.mockResolvedValue(true)
  })

  it('shows the email fields and none of the Telegram ones', async () => {
    const { w, button } = await mountCommunication()
    await openEmailForm(button, w)
    for (const label of [/smtp server/i, /connection security/i, /^username/i, /send from/i, /send to/i, /^password/i]) {
      expect(() => fieldByLabel(w, label)).not.toThrow()
    }
    for (const label of [/chat id/i, /workspace for inbound/i, /webhook secret/i, /^bot token/i]) {
      expect(() => fieldByLabel(w, label)).toThrow()
    }
    expect(w.text()).not.toMatch(/Telegram setup help.*How to find/s)
  })

  it('offers only encrypted connections', async () => {
    const { w, button } = await mountCommunication()
    await openEmailForm(button, w)
    const options = fieldByLabel(w, /connection security/i).findAll('option').map((o) => o.element.getAttribute('value'))
    expect(options).toEqual(['tls', 'starttls'])
  })

  it('stages an email connector with no webhook or workspace, and saves the password first', async () => {
    const { w, onSave, connectorsNow, button } = await mountCommunication()
    await openEmailForm(button, w)
    await fieldByLabel(w, /connector name/i).setValue('mail')
    await fieldByLabel(w, /smtp server/i).setValue('smtp.example.com')
    await fieldByLabel(w, /^username/i).setValue('robot@example.com')
    await fieldByLabel(w, /send from/i).setValue('robot@example.com')
    await fieldByLabel(w, /send to/i).setValue('owner@example.com')
    const password = fieldByLabel(w, /^password/i)
    expect(password.attributes('type')).toBe('password')
    await password.setValue('app-pass-qpzv-1234')
    await w.get('form').trigger('submit')

    const saved = connectorsNow().mail
    expect(saved?.type).toBe('email')
    expect(saved?.enabled).toBe(true)
    expect(saved?.settings).toEqual({ host: 'smtp.example.com', security: 'tls', username: 'robot@example.com', from: 'robot@example.com', to: 'owner@example.com' })
    expect(JSON.stringify(saved)).not.toContain('app-pass')

    await button(/save communication/i).trigger('click')
    await flushPromises()
    expect(AdminApiService.saveToolSecret).toHaveBeenCalledWith('connector', 'mail', 'app-pass-qpzv-1234')
    expect(onSave).toHaveBeenCalledTimes(1)
  })

  it('never puts the stored password into the edit form', async () => {
    vi.mocked(AdminApiService.fetchToolSecret).mockResolvedValue('***')
    const { w, button } = await mountCommunication({ mail: EMAIL })
    await button(/edit mail/i).trigger('click')
    expect((fieldByLabel(w, /^password/i).element as HTMLInputElement).value).toBe('')
    expect((fieldByLabel(w, /smtp server/i).element as HTMLInputElement).value).toBe('smtp.example.com')
    expect(w.text()).toMatch(/stored/i)
  })

  it('sends the fixed test email and says so', async () => {
    vi.mocked(AdminApiService.testConnector).mockResolvedValue({ status: 'sent' })
    const { button } = await mountCommunication({ mail: EMAIL })
    await button(/send test email/i).trigger('click')
    await flushPromises()
    expect(AdminApiService.testConnector).toHaveBeenCalledWith('mail')
    expect(toast.success).toHaveBeenCalled()
  })

  it('shows the fixed reason a test email failed', async () => {
    vi.mocked(AdminApiService.testConnector).mockRejectedValue(new Error('email: the mail server refused the sign-in; check the username and password'))
    const { w, button } = await mountCommunication({ mail: EMAIL })
    await button(/send test email/i).trigger('click')
    await flushPromises()
    expect(w.text()).toContain('the mail server refused the sign-in')
  })

  it('does not offer a test send for a Telegram connector', async () => {
    const { w } = await mountCommunication({ tg: { type: 'telegram', enabled: true, settings: { chat_id: '1' } } })
    expect(w.text()).not.toMatch(/send test email/i)
  })

  it('warns when agents are not confined from the files that hold the password', async () => {
    vi.mocked(AuthService.exposure).mockResolvedValue({ sandbox: { enabled: true, filesystem: 'none' } } as never)
    const { w } = await mountCommunication({ mail: EMAIL })
    expect(w.text()).toMatch(/not confined/i)
  })

  it('stays quiet about confinement when it is in force', async () => {
    const { w } = await mountCommunication({ mail: EMAIL })
    expect(w.text()).not.toMatch(/not confined/i)
  })

  it('removes an email connector without touching any webhook', async () => {
    const { connectorsNow, button } = await mountCommunication({ mail: EMAIL })
    await button(/remove mail/i).trigger('click')
    await flushPromises()
    expect(connectorsNow().mail).toBeUndefined()
    expect(AdminApiService.deleteToolSecret).toHaveBeenCalledWith('connector', 'mail')
    expect(AdminApiService.deleteConnectorWebhook).not.toHaveBeenCalled()
  })
})

describe('CommunicationSettings · email setup help', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(AdminApiService.fetchToolSecret).mockResolvedValue('')
    vi.mocked(AuthService.exposure).mockResolvedValue({ sandbox: { enabled: true, filesystem: 'landlock' } } as never)
  })

  it('offers the provider help on the email form only', async () => {
    const { w, button } = await mountCommunication()
    await button(/add connector/i).trigger('click')
    expect(w.text()).not.toMatch(/How to get your email settings/i)
    await fieldByLabel(w, /^type$/i).setValue('email')
    expect(w.text()).toMatch(/How to get your email settings/i)
  })

  it('links each provider page safely and drops the Gmail password spaces in its note', async () => {
    const { w, button } = await mountCommunication()
    await openEmailForm(button, w)
    const gmail = w.find('a[href="https://myaccount.google.com/apppasswords"]')
    expect(gmail.exists()).toBe(true)
    expect(gmail.attributes('target')).toBe('_blank')
    expect(gmail.attributes('rel')).toBe('noopener noreferrer')
    expect(w.find('[data-testid="email-provider-gmail"]').text()).toMatch(/spaces/i)
    for (const a of w.findAll('[data-testid^="email-provider-"] a')) expect(a.attributes('rel')).toBe('noopener noreferrer')
  })

  it('says Microsoft accounts are not supported yet instead of offering settings', async () => {
    const { w, button } = await mountCommunication()
    await openEmailForm(button, w)
    expect(w.text()).toMatch(/Outlook.*not supported yet/is)
    expect(w.find('[data-testid="use-settings-outlook"]').exists()).toBe(false)
  })

  it('fills the server, security and port from a provider and leaves everything else alone', async () => {
    const { w, button } = await mountCommunication()
    await openEmailForm(button, w)
    await fieldByLabel(w, /^username/i).setValue('me@icloud.com')
    await fieldByLabel(w, /^password/i).setValue('typed-secret')
    await fieldByLabel(w, /send to/i).setValue('me@icloud.com')
    await w.find('[data-testid="use-settings-icloud"]').trigger('click')
    expect((fieldByLabel(w, /smtp server/i).element as HTMLInputElement).value).toBe('smtp.mail.me.com')
    expect((fieldByLabel(w, /connection security/i).element as HTMLSelectElement).value).toBe('starttls')
    expect((fieldByLabel(w, /^port/i).element as HTMLInputElement).value).toBe('587')
    expect((fieldByLabel(w, /^username/i).element as HTMLInputElement).value).toBe('me@icloud.com')
    expect((fieldByLabel(w, /^password/i).element as HTMLInputElement).value).toBe('typed-secret')
    expect((fieldByLabel(w, /send to/i).element as HTMLInputElement).value).toBe('me@icloud.com')
  })

  it('fills Gmail with implicit TLS on 465', async () => {
    const { w, button } = await mountCommunication()
    await openEmailForm(button, w)
    await w.find('[data-testid="use-settings-gmail"]').trigger('click')
    expect((fieldByLabel(w, /smtp server/i).element as HTMLInputElement).value).toBe('smtp.gmail.com')
    expect((fieldByLabel(w, /connection security/i).element as HTMLSelectElement).value).toBe('tls')
    expect((fieldByLabel(w, /^port/i).element as HTMLInputElement).value).toBe('465')
  })
})
