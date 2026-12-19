import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ScriptDraftCard from '../../../../components/AgentIde/assistant/ScriptDraftCard.vue'
import { HttpError } from '../../../../services/httpClient'
import type { ScriptDraftCard as Card } from '../../../../types/agentHousekeeping'

const scripts = vi.hoisted(() => ({ list: vi.fn(), build: vi.fn(), cancel: vi.fn(), save: vi.fn(), remove: vi.fn() }))
vi.mock('../../../../services/agents/scriptsService', () => ({ ScriptsService: scripts }))
const push = vi.hoisted(() => vi.fn())
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))

const card = (over: Partial<Card> = {}): Card => ({ key: 'a|ws|b1', conversationId: 'a', workspace_id: 'ws', build: 'b1', request: 'sum the values', source: 'router', read: 'summary', ...over })
const ready = { id: 'b1', state: 'ready', request: 'sum the values', elapsed_seconds: 90, code: 'print("<b>hi</b>")', result: { total: 3 } }

async function mountCard(c: Card = card()) {
  const w = mount(ScriptDraftCard, { props: { card: c }, global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}

describe('ScriptDraftCard', () => {
  beforeEach(() => { vi.clearAllMocks(); vi.useFakeTimers() })
  afterEach(() => vi.useRealTimers())

  it('follows a running build by id, says how long it has run and can stop it', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'building', request: 'x', elapsed_seconds: 125 })
    scripts.cancel.mockResolvedValue(undefined)
    const w = await mountCard()
    expect(scripts.build).toHaveBeenCalledWith('b1')
    expect(w.get('[data-test="script-draft-progress"]').text()).toContain('2 min so far')
    scripts.build.mockResolvedValue({ id: 'b1', state: 'failed', failure: 'cancelled', sentence: 'The build was stopped.', request: 'x', elapsed_seconds: 130 })
    await w.get('[data-test="script-draft-cancel"]').trigger('click')
    await flushPromises()
    expect(scripts.cancel).toHaveBeenCalledWith('b1')
    expect(w.get('[data-test="script-draft-failed"]').text()).toBe('The build was stopped.')
  })

  it('keeps polling until the build is ready, then stops', async () => {
    scripts.build.mockResolvedValueOnce({ id: 'b1', state: 'waiting', request: 'x', elapsed_seconds: 0 }).mockResolvedValue(ready)
    const w = await mountCard()
    expect(w.text()).toContain('waiting for the model')
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    expect(w.find('[data-test="script-draft-add"]').exists()).toBe(true)
    const calls = scripts.build.mock.calls.length
    await vi.advanceTimersByTimeAsync(10000)
    expect(scripts.build.mock.calls.length).toBe(calls)
  })

  it('shows the result and the fixed chips, and the script only as escaped text behind a button', async () => {
    scripts.build.mockResolvedValue(ready)
    const w = await mountCard()
    expect(w.get('[data-test="script-draft-chips"]').text()).toContain('No internet')
    expect(w.get('[data-test="script-draft-result"]').text()).toContain('"total": 3')
    expect(w.find('[data-test="script-draft-code"]').exists()).toBe(false)
    await w.get('[data-test="script-draft-toggle"]').trigger('click')
    const code = w.get('[data-test="script-draft-code"]')
    expect(code.text()).toBe('print("<b>hi</b>")')
    expect(code.find('b').exists()).toBe(false)
  })

  it('adds the build under the name the owner gave and then says where to manage it', async () => {
    scripts.build.mockResolvedValue(ready)
    scripts.save.mockResolvedValue({})
    const w = await mountCard()
    await w.get('[data-test="script-draft-title"]').setValue('Sum of values')
    await w.get('[data-test="script-draft-add"]').trigger('click')
    await flushPromises()
    expect(scripts.save).toHaveBeenCalledWith({ build: 'b1', title: 'Sum of values', source: 'router', read: 'summary' })
    expect(w.emitted('added')).toHaveLength(1)
    expect(w.get('[data-test="script-draft-added"]').text()).toContain('Added')
  })

  it('says a forgotten build is gone and asks to ask again', async () => {
    scripts.build.mockRejectedValue(new HttpError('this build is no longer kept: ask again', '', 404))
    const w = await mountCard()
    expect(w.get('[data-test="script-draft-failed"]').text()).toContain('no longer kept')
    expect(w.find('[data-test="script-draft-add"]').exists()).toBe(false)
  })

  it('shows a failed build as the core worded it, and a refused save without losing the card', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'failed', failure: 'dry_run', sentence: 'The script did not run on your data.', request: 'x', elapsed_seconds: 5 })
    expect((await mountCard()).get('[data-test="script-draft-failed"]').text()).toBe('The script did not run on your data.')
    scripts.build.mockResolvedValue(ready)
    scripts.save.mockRejectedValue(new HttpError('at most 12 scripts can be saved: remove one first', '', 409))
    const w = await mountCard()
    await w.get('[data-test="script-draft-add"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="script-draft-error"]').text()).toContain('at most 12')
    expect(w.find('[data-test="script-draft-add"]').exists()).toBe(true)
  })
})
