import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PanelActions from '../../../components/panels/PanelActions.vue'
import type { PanelAction } from '../../../types/panels'

const service = vi.hoisted(() => ({ press: vi.fn() }))
vi.mock('../../../services/agents/panelsService', () => ({ PanelsService: service }))
const confirmMock = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm: confirmMock }) }))
const refused = vi.hoisted(() => ({ value: false }))
vi.mock('../../../services/httpClient', () => ({ isPassphraseRefused: () => refused.value }))

const actions: PanelAction[] = [{ label: 'Restart', tool: 'mcp__nh__restart', args: { target: 'plug' } }]

describe('PanelActions', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    refused.value = false
  })

  it('shows the exact call before anything runs, and runs nothing when the owner says no', async () => {
    confirmMock.mockResolvedValue(false)
    const w = mount(PanelActions, { props: { panelId: 'tv', actions }, global: { stubs: { Icon: true } } })
    await w.get('[data-test="panel-action"]').trigger('click')
    await flushPromises()
    const asked = confirmMock.mock.calls[0]?.[0]
    expect(asked.message).toContain('mcp__nh__restart')
    expect(asked.message).toContain('plug')
    expect(service.press).not.toHaveBeenCalled()
  })

  it('presses once, shows the answer as text, and asks the card to read again', async () => {
    confirmMock.mockResolvedValue(true)
    service.press.mockResolvedValue({ ok: true, text: 'restarted' })
    const w = mount(PanelActions, { props: { panelId: 'tv', actions }, global: { stubs: { Icon: true } } })
    await w.get('[data-test="panel-action"]').trigger('click')
    await flushPromises()
    expect(service.press).toHaveBeenCalledWith('tv', 0)
    expect(w.get('[data-test="panel-action-answer"]').text()).toContain('restarted')
    expect(w.emitted('pressed')).toHaveLength(1)
  })

  // Live check 14 of the Tier A handoff: pressing a button twice quickly. The confirmation is awaited before a press is marked as running, so a second
  // click used to open a second confirmation; now it is ignored while the first is open, and the server still refuses a second press that gets through.
  it('ignores a second press while the first one is waiting for its confirmation or its answer', async () => {
    let answerConfirm: (ok: boolean) => void = () => undefined
    confirmMock.mockImplementation(() => new Promise<boolean>((resolve) => { answerConfirm = resolve }))
    let finish: (v: { ok: boolean; text: string }) => void = () => undefined
    service.press.mockImplementation(() => new Promise((resolve) => { finish = resolve }))
    const w = mount(PanelActions, { props: { panelId: 'tv', actions }, global: { stubs: { Icon: true } } })
    const button = w.get('[data-test="panel-action"]')
    await button.trigger('click')
    await button.trigger('click')
    await flushPromises()
    expect(confirmMock).toHaveBeenCalledTimes(1)
    answerConfirm(true)
    await flushPromises()
    await button.trigger('click')
    expect(confirmMock).toHaveBeenCalledTimes(1)
    finish({ ok: true, text: 'restarted' })
    await flushPromises()
    expect(service.press).toHaveBeenCalledTimes(1)
    await button.trigger('click')
    await flushPromises()
    expect(confirmMock).toHaveBeenCalledTimes(2)
  })

  it('says nothing when the passphrase dialog was closed, and shows any other failure', async () => {
    confirmMock.mockResolvedValue(true)
    refused.value = true
    service.press.mockRejectedValue(new Error('closed'))
    const w = mount(PanelActions, { props: { panelId: 'tv', actions }, global: { stubs: { Icon: true } } })
    await w.get('[data-test="panel-action"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test="panel-action-answer"]').exists()).toBe(false)
    refused.value = false
    service.press.mockRejectedValue(new Error('the button was pressed a moment ago'))
    await w.get('[data-test="panel-action"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="panel-action-answer"]').text()).toContain('a moment ago')
  })

  it('asks for the typed values first, shows them in the call, and sends them with the press', async () => {
    confirmMock.mockResolvedValue(true)
    service.press.mockResolvedValue({ ok: true, text: 'echo: hello' })
    const asking: PanelAction[] = [
      { label: 'Say', tool: 'mcp__files__echo', args: { loud: 'no' }, inputs: [{ name: 'text', label: 'What to say', kind: 'text' }, { name: 'times', label: 'Times', kind: 'number' }] },
    ]
    const w = mount(PanelActions, { props: { panelId: 'tv', actions: asking }, global: { stubs: { Icon: true } } })
    await w.get('[data-test="panel-action"]').trigger('click')
    await flushPromises()
    expect(confirmMock).not.toHaveBeenCalled()
    const fields = w.findAll('[data-test="panel-action-input"]')
    expect(fields).toHaveLength(2)
    expect(w.get('[data-test="panel-action-form"]').text()).toContain('What to say')
    await fields[0]!.setValue(' hello ')
    await fields[1]!.setValue('2')
    await w.get('[data-test="panel-action-form"]').trigger('submit')
    await flushPromises()
    const asked = confirmMock.mock.calls[0]?.[0]
    expect(asked.message).toContain('"text":"hello"')
    expect(asked.message).toContain('"times":2')
    expect(service.press).toHaveBeenCalledWith('tv', 0, { text: 'hello', times: 2 })
    expect(w.find('[data-test="panel-action-form"]').exists()).toBe(false)
  })

  it('runs nothing while a value is missing, and Cancel closes the form', async () => {
    const asking: PanelAction[] = [{ label: 'Say', tool: 'mcp__files__echo', inputs: [{ name: 'text', label: 'What to say', kind: 'text' }] }]
    const w = mount(PanelActions, { props: { panelId: 'tv', actions: asking }, global: { stubs: { Icon: true } } })
    await w.get('[data-test="panel-action"]').trigger('click')
    await w.get('[data-test="panel-action-form"]').trigger('submit')
    await flushPromises()
    expect(confirmMock).not.toHaveBeenCalled()
    expect(w.get('[data-test="panel-action-form-problem"]').text()).toContain('What to say')
    await w.get('[data-test="panel-action-cancel"]').trigger('click')
    expect(w.find('[data-test="panel-action-form"]').exists()).toBe(false)
    expect(service.press).not.toHaveBeenCalled()
  })
})
