import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ScriptDraftCard from '../../../../components/AgentIde/assistant/ScriptDraftCard.vue'
import { HttpError } from '../../../../services/httpClient'
import { clearScriptTarget, setScriptTarget } from '../../../../utils/assistant/scriptChange'
import type { ScriptDraftCard as Card } from '../../../../types/agentHousekeeping'

const scripts = vi.hoisted(() => ({ list: vi.fn(), build: vi.fn(), cancel: vi.fn(), save: vi.fn(), remove: vi.fn(), restore: vi.fn(), panel: vi.fn() }))
vi.mock('../../../../services/agents/scriptsService', () => ({ ScriptsService: scripts }))
const panels = vi.hoisted(() => ({ add: vi.fn(), list: vi.fn() }))
vi.mock('../../../../services/agents/panelsService', () => ({ PanelsService: panels }))
const place = vi.hoisted(() => vi.fn())
vi.mock('../../../../composables/panels/usePanelDraftActions', () => ({ placeOnHome: place }))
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
  beforeEach(() => { vi.clearAllMocks(); vi.useFakeTimers(); clearScriptTarget() })
  afterEach(() => vi.useRealTimers())

  it('follows a running build by id, says how long it has run and can stop it', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'building', request: 'x', elapsed_seconds: 125 })
    scripts.cancel.mockResolvedValue(undefined)
    const w = await mountCard()
    expect(scripts.build).toHaveBeenCalledWith('b1')
    expect(w.get('[data-test="script-draft-progress"]').text()).toContain('2:05')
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
    expect(text).toContain('Step 1 · The model is thinking')
    expect(text).not.toContain('characters')
    expect(text).toContain('0:45')
    expect(w.find('[data-test="script-draft-quiet"]').exists()).toBe(false)
    expect(w.find('[data-test="script-draft-log"]').exists(), 'one step is the status line itself').toBe(false)
    scripts.build.mockResolvedValue({ id: 'b1', state: 'building', stage: 'fixing', try: 2, idle_seconds: 120, request: 'x', elapsed_seconds: 200 })
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    expect(w.get('[data-test="script-draft-progress"]').text()).toContain('rewriting it')
    expect(w.get('[data-test="script-draft-progress"]').text()).toContain('second try')
    expect(w.get('[data-test="script-draft-log"]').findAll('li')).toHaveLength(2)
    expect(w.get('[data-test="script-draft-quiet"]').text()).toContain('Nothing has changed for 120 s')
  })

  it('numbers the steps in the order they happen, so a build with no thinking step has no gap', async () => {
    scripts.build.mockResolvedValue({ id: 'b1', state: 'building', stage: 'asking', request: 'x', elapsed_seconds: 1 })
    const w = await mountCard()
    expect(w.get('[data-test="script-draft-progress"]').text()).toContain('Step 1 · Sent to the model')
    scripts.build.mockResolvedValue({ id: 'b1', state: 'building', stage: 'writing', request: 'x', elapsed_seconds: 4 })
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    const text = w.get('[data-test="script-draft-progress"]').text()
    expect(text).toContain('Step 2 · The model is writing the script')
    expect(text).not.toContain('of 4')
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

  it('adds the script and puts its panel on Home with one press, and then says so', async () => {
    scripts.build.mockResolvedValue(ready)
    scripts.save.mockResolvedValue({ id: 'sum_of_values' })
    const draft = { id: 'sum', title: 'Sum', pieces: [{ kind: 'table', title: 'Sum', tool: 'script_sum_of_values' }] }
    scripts.panel.mockResolvedValue(draft)
    panels.add.mockResolvedValue(draft)
    place.mockResolvedValue(undefined)
    const w = await mountCard()
    await w.get('[data-test="script-draft-title"]').setValue('Sum of values')
    await w.get('[data-test="script-draft-add"]').trigger('click')
    await flushPromises()
    expect(scripts.save).toHaveBeenCalledWith({ build: 'b1', title: 'Sum of values', source: 'router', read: 'summary' })
    expect(scripts.panel).toHaveBeenCalledWith('sum_of_values')
    expect(panels.add).toHaveBeenCalledWith(draft)
    expect(place).toHaveBeenCalledWith(draft)
    expect(w.emitted('added')?.[0]).toEqual(['sum_of_values'])
    expect(w.emitted('placed')).toHaveLength(1)
    expect(w.get('[data-test="script-draft-added"]').text()).toContain('shown on your dashboard')
    expect(w.findAll('[data-test="script-draft-add"]')).toHaveLength(0)
    await w.get('[data-test="script-draft-open-dashboard"]').trigger('click')
    expect(push).toHaveBeenCalled()
  })

  it('when the panel fails after the script saved, pressing again repeats only the panel', async () => {
    scripts.build.mockResolvedValue(ready)
    scripts.save.mockResolvedValue({ id: 'sum_of_values' })
    scripts.panel.mockResolvedValue({ id: 'sum' })
    panels.add.mockRejectedValueOnce(new HttpError('passphrase needed', '', 403)).mockResolvedValue({ id: 'sum' })
    place.mockResolvedValue(undefined)
    const w = await mountCard()
    await w.get('[data-test="script-draft-add"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="script-draft-error"]').text()).toContain('passphrase')
    expect(w.get('[data-test="script-draft-added"]').text()).toContain('not on the dashboard yet')
    await w.get('[data-test="script-draft-add"]').trigger('click')
    await flushPromises()
    expect(scripts.save, 'the script is never saved twice').toHaveBeenCalledTimes(1)
    expect(panels.add).toHaveBeenCalledTimes(2)
    expect(w.emitted('placed')).toHaveLength(1)
  })

  it('says a closed build is no longer kept in plain words, not as an error', async () => {
    scripts.build.mockRejectedValue(new HttpError('this build is no longer kept: ask again', '', 404))
    scripts.list.mockResolvedValue({ enabled: true, scripts: [], max: 12 })
    const w = await mountCard()
    expect(w.get('[data-test="script-draft-gone"]').text()).toContain('no longer kept')
    expect(w.get('[data-test="script-draft-label"]').text()).not.toMatch(/forgotten|not built/i)
    expect(w.find('[role="alert"]').exists()).toBe(false)
    expect(w.classes()).not.toContain('is-failed')
    expect(w.find('[data-test="script-draft-add"]').exists()).toBe(false)
    await w.get('[data-test="script-draft-open-panels"]').trigger('click')
    expect(push).toHaveBeenCalled()
  })

  const closedScript = { id: 'sum_of_values', source: 'router', read: 'summary', request: 'sum the values', tool: 'script_sum_of_values' }

  it('shows a closed build as added and on the dashboard only when a saved panel draws its script', async () => {
    scripts.build.mockRejectedValue(new HttpError('this build is no longer kept: ask again', '', 404))
    scripts.list.mockResolvedValue({ enabled: true, scripts: [closedScript], max: 12 })
    panels.list.mockResolvedValue({ enabled: true, panels: [{ id: 'sum', title: 'Sum', pieces: [{ kind: 'table', title: 'Sum', tool: 'script_sum_of_values' }] }], tools: [] })
    const w = await mountCard()
    expect(w.find('[data-test="script-draft-gone"]').exists()).toBe(false)
    expect(w.emitted('added')?.[0]).toEqual(['sum_of_values'])
    expect(w.emitted('placed')).toHaveLength(1)
    expect(w.get('[data-test="script-draft-label"]').text()).toContain('on your dashboard')
  })

  it('shows a closed build whose script has no panel as added only, with a way to Panels', async () => {
    scripts.build.mockRejectedValue(new HttpError('this build is no longer kept: ask again', '', 404))
    scripts.list.mockResolvedValue({ enabled: true, scripts: [closedScript], max: 12 })
    panels.list.mockResolvedValue({ enabled: true, panels: [{ id: 'x', title: 'X', pieces: [{ kind: 'number', title: 'X', tool: 'other' }] }], tools: [] })
    const w = await mountCard()
    expect(w.emitted('added')?.[0]).toEqual(['sum_of_values'])
    expect(w.emitted('placed')).toBeUndefined()
    expect(w.get('[data-test="script-draft-label"]').text()).not.toContain('dashboard')
    expect(w.get('[data-test="script-draft-added"]').text()).toContain('Added to your scripts')
    expect(w.find('[data-test="script-draft-open-panels"]').exists()).toBe(true)
  })

  it('keeps the steps behind a button once the build is ready', async () => {
    scripts.build.mockResolvedValueOnce({ id: 'b1', state: 'building', stage: 'thinking', request: 'x', elapsed_seconds: 5 }).mockResolvedValue(ready)
    const w = await mountCard()
    await vi.advanceTimersByTimeAsync(3000)
    await flushPromises()
    expect(w.find('[data-test="script-draft-log"]').exists()).toBe(false)
    await w.get('[data-test="script-draft-log-toggle"]').trigger('click')
    const lines = w.get('[data-test="script-draft-log"]').findAll('li').map((l) => l.text())
    expect(lines).toHaveLength(2)
    expect(lines[1]).toContain('Ready')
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

  describe('replacing a saved script', () => {
    const saved = (id: string, source = 'router') => ({ id, title: `T ${id}`, request: 'r', source, read: 'summary', code: 'c', tool: `script_${id}` })
    const withSaved = (list: unknown[], max = 12) => scripts.list.mockResolvedValue({ enabled: true, scripts: list, max })

    it('offers a script over an MCP read only for a build over an MCP read, not one of an HTTP source that shares its name', async () => {
      scripts.build.mockResolvedValue(ready)
      withSaved([saved('a'), { ...saved('m'), source_kind: 'mcp' }])
      const w = await mountCard()
      expect(w.get('[data-test="script-draft-target"]').findAll('option').map((o) => o.text())).toEqual(['Add as a new script', 'Replace “T a”'])
      await w.setProps({ card: card({ source_kind: 'mcp' }) })
      expect(w.get('[data-test="script-draft-target"]').findAll('option').map((o) => o.text())).toEqual(['Add as a new script', 'Replace “T m”'])
    })

    it('offers only the scripts over the same source and defaults to adding a new one', async () => {
      scripts.build.mockResolvedValue(ready)
      withSaved([saved('a'), saved('b', 'plex')])
      const w = await mountCard()
      const options = w.get('[data-test="script-draft-target"]').findAll('option').map((o) => o.text())
      expect(options).toEqual(['Add as a new script', 'Replace “T a”'])
      expect((w.get('[data-test="script-draft-target"]').element as HTMLSelectElement).value).toBe('')
      expect(w.get('[data-test="script-draft-add"]').text()).toBe('Add to dashboard')
    })

    it('preselects the script "Change it" named, and only for a build over its source', async () => {
      scripts.build.mockResolvedValue(ready)
      withSaved([saved('a'), saved('c')])
      setScriptTarget({ id: 'c', title: 'T c', source: 'router' }, Date.now())
      const w = await mountCard(card({ offeredAt: Date.now() + 1 }))
      expect((w.get('[data-test="script-draft-target"]').element as HTMLSelectElement).value).toBe('c')
      expect(w.get('[data-test="script-draft-add"]').text()).toBe('Replace the script')
      expect(w.find('[data-test="script-draft-title"]').exists(), 'a replace keeps its name').toBe(false)
      expect(w.get('[data-test="script-draft-replace-note"]').text()).toContain('every panel on it stay')
      const other = await mountCard(card({ source: 'plex', key: 'x|ws|b2', offeredAt: Date.now() + 1 }))
      expect(other.find('[data-test="script-draft-target"]').exists()).toBe(false)
    })

    it('gives the choice only to a card offered after it, only once, and not after it expired', async () => {
      scripts.build.mockResolvedValue(ready)
      withSaved([saved('a')])
      setScriptTarget({ id: 'a', title: 'T a', source: 'router' }, Date.now())
      const older = await mountCard(card({ key: 'old|ws|b0', offeredAt: Date.now() - 60_000 }))
      expect((older.get('[data-test="script-draft-target"]').element as HTMLSelectElement).value, 'an older ready card in the chat never takes it').toBe('')
      const first = await mountCard(card({ key: 'new|ws|b1', offeredAt: Date.now() + 1 }))
      expect((first.get('[data-test="script-draft-target"]').element as HTMLSelectElement).value).toBe('a')
      const second = await mountCard(card({ key: 'next|ws|b2', offeredAt: Date.now() + 2 }))
      expect((second.get('[data-test="script-draft-target"]').element as HTMLSelectElement).value, 'the first card claimed it').toBe('')
      const again = await mountCard(card({ key: 'new|ws|b1', offeredAt: Date.now() + 1 }))
      expect((again.get('[data-test="script-draft-target"]').element as HTMLSelectElement).value, 'the same card still has it after a reload').toBe('a')
    })

    it('does not use a choice made more than half an hour ago', async () => {
      scripts.build.mockResolvedValue(ready)
      withSaved([saved('a')])
      setScriptTarget({ id: 'a', title: 'T a', source: 'router' }, Date.now() - 31 * 60_000)
      const w = await mountCard(card({ offeredAt: Date.now() }))
      expect((w.get('[data-test="script-draft-target"]').element as HTMLSelectElement).value).toBe('')
    })

    it('ignores a preselected script that is no longer saved', async () => {
      scripts.build.mockResolvedValue(ready)
      withSaved([saved('a')])
      setScriptTarget({ id: 'gone', title: 'Gone', source: 'router' }, Date.now())
      const w = await mountCard(card({ offeredAt: Date.now() + 1 }))
      expect((w.get('[data-test="script-draft-target"]').element as HTMLSelectElement).value).toBe('')
    })

    it('replaces in place and draws no panel, then says so and keeps the id', async () => {
      scripts.build.mockResolvedValue(ready)
      withSaved([saved('a')])
      scripts.save.mockResolvedValue({ id: 'a' })
      const w = await mountCard()
      await w.get('[data-test="script-draft-target"]').setValue('a')
      await w.get('[data-test="script-draft-add"]').trigger('click')
      await flushPromises()
      expect(scripts.save).toHaveBeenCalledWith({ build: 'b1', title: '', source: 'router', read: 'summary', replaces: 'a' })
      expect(scripts.panel).not.toHaveBeenCalled()
      expect(panels.add).not.toHaveBeenCalled()
      expect(place).not.toHaveBeenCalled()
      expect(w.emitted('replaced')?.[0]).toEqual(['a'])
      expect(w.emitted('placed')).toBeUndefined()
      expect(w.get('[data-test="script-draft-replaced"]').text()).toContain('Replaced the script')
      expect(w.get('[data-test="script-draft-label"]').text()).toBe('Script replaced')
    })

    it('says a replaced card was replaced after a reload', async () => {
      scripts.list.mockResolvedValue({ enabled: true, scripts: [saved('a')], max: 12 })
      const w = await mountCard(card({ added: true, replaced: true, scriptId: 'a' }))
      expect(w.find('[data-test="script-draft-replaced"]').exists()).toBe(true)
    })

    it('names the panels that would go blank and replaces anyway only on a second press', async () => {
      scripts.build.mockResolvedValue(ready)
      withSaved([saved('a')])
      scripts.save.mockRejectedValueOnce(new HttpError('panels on this script would show nothing from the new one: Total panel', '', 409, 'panels_blank', 'Total panel')).mockResolvedValue({ id: 'a' })
      const w = await mountCard()
      await w.get('[data-test="script-draft-target"]').setValue('a')
      await w.get('[data-test="script-draft-add"]').trigger('click')
      await flushPromises()
      expect(w.get('[data-test="script-draft-blank"]').text()).toBe('These panels would show nothing from the new script: Total panel. Replace anyway, or add it as a new script.')
      expect(w.emitted('replaced')).toBeUndefined()
      await w.get('[data-test="script-draft-force"]').trigger('click')
      await flushPromises()
      expect(scripts.save).toHaveBeenLastCalledWith({ build: 'b1', title: '', source: 'router', read: 'summary', replaces: 'a', force: true })
      expect(w.emitted('replaced')?.[0]).toEqual(['a'])
    })

    it('choosing to add a new script instead clears the warning', async () => {
      scripts.build.mockResolvedValue(ready)
      withSaved([saved('a')])
      scripts.save.mockRejectedValue(new HttpError('panels on this script would show nothing from the new one: P', '', 409, 'panels_blank', 'P'))
      const w = await mountCard()
      await w.get('[data-test="script-draft-target"]').setValue('a')
      await w.get('[data-test="script-draft-add"]').trigger('click')
      await flushPromises()
      await w.get('[data-test="script-draft-target"]').setValue('')
      expect(w.find('[data-test="script-draft-blank"]').exists()).toBe(false)
    })

    it('a script removed meanwhile is said in words and the build can still be added as new', async () => {
      scripts.build.mockResolvedValue(ready)
      scripts.list.mockResolvedValueOnce({ enabled: true, scripts: [saved('a')], max: 12 }).mockResolvedValue({ enabled: true, scripts: [], max: 12 })
      scripts.save.mockRejectedValue(new HttpError('the script to replace is no longer saved: add this one as a new script', '', 404))
      const w = await mountCard()
      await w.get('[data-test="script-draft-target"]').setValue('a')
      await w.get('[data-test="script-draft-add"]').trigger('click')
      await flushPromises()
      expect(w.get('[data-test="script-draft-error"]').text()).toContain('no longer saved')
      expect(w.find('[data-test="script-draft-gone"]').exists(), 'the build itself is not closed').toBe(false)
      expect(w.get('[data-test="script-draft-add"]').text()).toBe('Add to dashboard')
    })

    it('a replace that finds its build already taken says the script was replaced when the script now holds that request', async () => {
      scripts.build.mockResolvedValue(ready)
      scripts.list.mockResolvedValueOnce({ enabled: true, scripts: [saved('a')], max: 12 }).mockResolvedValue({ enabled: true, scripts: [{ ...saved('a'), request: 'sum the values' }], max: 12 })
      panels.list.mockResolvedValue({ panels: [] })
      scripts.save.mockRejectedValue(new HttpError('this build is no longer kept: ask again', '', 404))
      const w = await mountCard()
      await w.get('[data-test="script-draft-target"]').setValue('a')
      await w.get('[data-test="script-draft-add"]').trigger('click')
      await flushPromises()
      expect(w.get('[data-test="script-draft-label"]').text()).toBe('Script replaced')
      expect(w.emitted('replaced')?.[0]).toEqual(['a'])
    })

    it('a full list allows only a replace, and a full list with nothing to replace says to remove one', async () => {
      scripts.build.mockResolvedValue(ready)
      withSaved([saved('a'), saved('b')], 2)
      const w = await mountCard()
      expect((w.get('[data-test="script-draft-target"]').element as HTMLSelectElement).value).toBe('a')
      expect(w.get('[data-test="script-draft-target"]').findAll('option')[0]!.attributes('disabled')).toBeDefined()
      withSaved([saved('a', 'plex'), saved('b', 'plex')], 2)
      const none = await mountCard(card({ key: 'x|ws|b3' }))
      expect(none.get('[data-test="script-draft-full"]').text()).toContain('remove one')
      expect(none.get('[data-test="script-draft-add"]').attributes('disabled')).toBeDefined()
    })
  })
})
