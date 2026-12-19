import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ScriptDraftCard from '../../../../components/AgentIde/assistant/ScriptDraftCard.vue'
import { HttpError } from '../../../../services/httpClient'
import type { ScriptDraftCard as Card } from '../../../../types/agentHousekeeping'
import type { PanelRequest } from '../../../../types/panels'

const scripts = vi.hoisted(() => ({ list: vi.fn(), build: vi.fn(), cancel: vi.fn(), save: vi.fn(), remove: vi.fn(), restore: vi.fn(), panel: vi.fn() }))
vi.mock('../../../../services/agents/scriptsService', () => ({ ScriptsService: scripts }))
const push = vi.hoisted(() => vi.fn())
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))

const card = (over: Partial<Card> = {}): Card => ({ key: 'a|ws|b1', conversationId: 'a', workspace_id: 'ws', build: 'b1', request: 'sum the values', source: 'router', read: 'summary', ...over })
const ready = { id: 'b1', state: 'ready', request: 'sum the values', elapsed_seconds: 90, code: 'print("<b>hi</b>")', result: { total: 3 } }

async function mountCard(c: Card = card(), offerPanel?: (panel: unknown) => PanelRequest) {
  const w = mount(ScriptDraftCard, { props: { card: c, ...(offerPanel ? { offerPanel } : {}) }, global: { stubs: { Icon: true } } })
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

  it('says what a running build is doing, as a step with no character count, and warns when nothing has changed for a while', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'building', stage: 'thinking', chars: 12345, idle_seconds: 3, request: 'x', elapsed_seconds: 45 })
    const w = await mountCard()
    const text = w.get('[data-test="script-draft-progress"]').text()
    expect(text).toContain('Step 2 of 4 · The model is thinking')
    expect(text).not.toContain('characters')
    expect(text).toContain('45 s so far')
    expect(w.find('[data-test="script-draft-quiet"]').exists()).toBe(false)
    expect(w.get('[data-test="script-draft-why"]').text()).toContain('1 to 4 minutes')
    scripts.build.mockResolvedValue({ id: 'b1', state: 'building', stage: 'fixing', try: 2, idle_seconds: 120, request: 'x', elapsed_seconds: 200 })
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    expect(w.get('[data-test="script-draft-progress"]').text()).toContain('rewriting it')
    expect(w.get('[data-test="script-draft-progress"]').text()).toContain('second try')
    expect(w.get('[data-test="script-draft-quiet"]').text()).toContain('Nothing has changed for 120 s')
  })

  it('shows why a script that was written failed, as plain text', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'failed', failure: 'dry_run', sentence: "The script did not work on today's data.", detail: 'The script crashed on your data: KeyError on line 4: x = it["<b>m</b>"].', try: 2, request: 'x', elapsed_seconds: 130 })
    const w = await mountCard()
    const detail = w.get('[data-test="script-draft-detail"]')
    expect(detail.text()).toContain('KeyError on line 4')
    expect(detail.text()).toContain('asked once more')
    expect(detail.find('b').exists()).toBe(false)
  })

  it('explains a cannot with the builder reason and the fields the data holds, as plain text', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'failed', failure: 'cannot', sentence: 'The data does not hold what this needs.', reason: 'no size field <b>x</b>', fields: ['Items[*].Name', 'Items[*].Id'], request: 'x', elapsed_seconds: 5 })
    const w = await mountCard()
    expect(w.get('[data-test="script-draft-reason"]').text()).toContain('no size field <b>x</b>')
    expect(w.find('[data-test="script-draft-reason"] b').exists()).toBe(false)
    expect(w.get('[data-test="script-draft-fields"]').text()).toContain('Items[*].Name, Items[*].Id')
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
    expect(w.find('[data-test="script-draft-chips"]').exists()).toBe(false)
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

  it('says an added script was removed and adds it back as it was', async () => {
    scripts.list.mockResolvedValue({ enabled: true, scripts: [], max: 12 })
    scripts.restore.mockResolvedValue({ id: 'sum_of_values_2' })
    const w = await mountCard(card({ added: true, scriptId: 'sum_of_values' }))
    expect(scripts.build).not.toHaveBeenCalled()
    expect(w.get('[data-test="script-draft-removed"]').text()).toContain('Removed from your scripts')
    await w.get('[data-test="script-draft-add-again"]').trigger('click')
    await flushPromises()
    expect(scripts.restore).toHaveBeenCalledWith('sum_of_values')
    expect(w.emitted('added')?.[0]).toEqual(['sum_of_values_2'])
    expect(w.find('[data-test="script-draft-removed"]').exists()).toBe(false)
  })

  it('shows an added script that is still saved as added, and keeps the id it was saved under', async () => {
    scripts.list.mockResolvedValue({ enabled: true, scripts: [{ id: 'sum_of_values' }], max: 12 })
    const w = await mountCard(card({ added: true, scriptId: 'sum_of_values' }))
    expect(w.find('[data-test="script-draft-removed"]').exists()).toBe(false)
    expect(w.find('[data-test="script-draft-added"]').exists()).toBe(true)
    scripts.build.mockResolvedValue(ready)
    scripts.save.mockResolvedValue({ id: 'sum_of_values' })
    const fresh = await mountCard()
    await fresh.get('[data-test="script-draft-add"]').trigger('click')
    await flushPromises()
    expect(fresh.emitted('added')?.[0]).toEqual(['sum_of_values'])
  })

  const added = { enabled: true, scripts: [{ id: 'sum_of_values' }], max: 12 }

  it('drafts a panel over what the saved script prints, hands it to the chat and says it is there only when it is', async () => {
    scripts.list.mockResolvedValue(added)
    const draft = { id: 'sum', title: 'Sum', every: 60, pieces: [{ kind: 'table', title: 'Sum', tool: 'script_sum_of_values' }] }
    scripts.panel.mockResolvedValue(draft)
    const offer = vi.fn((): PanelRequest => 'shown')
    const w = await mountCard(card({ added: true, scriptId: 'sum_of_values' }), offer)
    await w.get('[data-test="script-draft-panel"]').trigger('click')
    await flushPromises()
    expect(scripts.panel).toHaveBeenCalledWith('sum_of_values')
    expect(offer).toHaveBeenCalledWith(draft)
    expect(w.get('[data-test="script-draft-panel-offered"]').text()).toContain('add it there')
  })

  it('says so when a panel like it is already added, and when the chat could not show the draft', async () => {
    scripts.list.mockResolvedValue(added)
    scripts.panel.mockResolvedValue({ id: 'sum' })
    const already = await mountCard(card({ added: true, scriptId: 'sum_of_values' }), () => 'added')
    await already.get('[data-test="script-draft-panel"]').trigger('click')
    await flushPromises()
    expect(already.get('[data-test="script-draft-panel-already"]').text()).toContain('already added')
    expect(already.find('[data-test="script-draft-panel-offered"]').exists()).toBe(false)
    const refused = await mountCard(card({ added: true, scriptId: 'sum_of_values' }), () => 'invalid')
    await refused.get('[data-test="script-draft-panel"]').trigger('click')
    await flushPromises()
    expect(refused.find('[data-test="script-draft-panel-offered"]').exists()).toBe(false)
    expect(refused.get('[data-test="script-draft-error"]').text()).toContain('Panels')
  })

  it('offers the panel right after adding, for the id the save answered with', async () => {
    scripts.build.mockResolvedValue(ready)
    scripts.save.mockResolvedValue({ id: 'sum_of_values' })
    scripts.panel.mockResolvedValue({ id: 'sum' })
    const w = await mountCard(card(), () => 'shown')
    await w.get('[data-test="script-draft-add"]').trigger('click')
    await flushPromises()
    await w.get('[data-test="script-draft-panel"]').trigger('click')
    await flushPromises()
    expect(scripts.panel).toHaveBeenCalledWith('sum_of_values')
  })

  it('says why no panel could be drafted and offers nothing', async () => {
    scripts.list.mockResolvedValue(added)
    scripts.panel.mockRejectedValue(new HttpError("the script's answer has nothing a panel can draw", '', 422))
    const offer = vi.fn((): PanelRequest => 'shown')
    const w = await mountCard(card({ added: true, scriptId: 'sum_of_values' }), offer)
    await w.get('[data-test="script-draft-panel"]').trigger('click')
    await flushPromises()
    expect(offer).not.toHaveBeenCalled()
    expect(w.get('[data-test="script-draft-error"]').text()).toContain('nothing a panel can draw')
    expect(w.find('[data-test="script-draft-panel-offered"]').exists()).toBe(false)
    expect((w.get('[data-test="script-draft-panel"]').element as HTMLButtonElement).disabled).toBe(false)
  })

  it('points a forgotten build at the Panels page, where an added script lives', async () => {
    scripts.build.mockRejectedValue(new HttpError('this build is no longer kept: ask again', '', 404))
    const w = await mountCard()
    expect(w.get('[data-test="script-draft-failed"]').text()).toContain('Panels, Scripts')
    await w.get('[data-test="script-draft-open-panels"]').trigger('click')
    expect(push).toHaveBeenCalled()
  })
})
