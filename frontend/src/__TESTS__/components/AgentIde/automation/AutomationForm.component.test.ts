import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '../../../../router'
import type { AdminState } from '../../../../types/admin'
import type { Automation } from '../../../../types/dispatcher'

vi.mock('../../../../composables/settings/useHostNetworkState', () => ({
  useHostNetworkState: () => ({ hostNetworkOff: computed(() => false), hostNetworkKnown: computed(() => true), load: vi.fn() }),
}))
const adminState = ref<AdminState | null>({
  models: [{ name: 'qwen', provider: 'local', endpoint: '', active: false, ready: false }],
  config: { providers: {}, communication: { connectors: { 'my-telegram': { type: 'telegram', enabled: true, settings: {} }, 'old-bot': { type: 'telegram', enabled: false, settings: {} } } } },
} as unknown as AdminState)
// The picker asks the server to preview a schedule.
const previewMock = vi.hoisted(() => vi.fn())
vi.mock('../../../../services/automation/dispatcherService', () => ({
  DispatcherService: { previewSchedule: previewMock },
}))
// Saving a written task goes through the shared file writer; playbooks come from the template service.
const { writeFileMock, listTemplatesMock, getTemplateMock, confirmMock } = vi.hoisted(() => ({ writeFileMock: vi.fn(), listTemplatesMock: vi.fn(), getTemplateMock: vi.fn(), confirmMock: vi.fn() }))
const profileService = vi.hoisted(() => ({
  list: vi.fn().mockResolvedValue([
    { id: 'research', name: 'Research', summary: 'Finds and cites.', source: 'builtin', answer_first: true, may_ask: true, memory_save: 'model', reminders: false, default_for: [] },
    { id: 'task-runner', name: 'Task runner', summary: 'Runs unattended.', source: 'builtin', answer_first: false, may_ask: false, memory_save: 'model', reminders: false, default_for: ['automation'] },
    { id: 'security-auditor', name: 'Security auditor', summary: 'Scans.', source: 'builtin', answer_first: false, may_ask: false, memory_save: 'off', reminders: false, default_for: [] },
  ]),
}))
vi.mock('../../../../services/profile/profileService', () => ({ ProfileService: profileService }))
vi.mock('../../../../services/netaudit/netauditService', () => ({ NetauditService: { readiness: vi.fn().mockResolvedValue({ ready: true, requirements: [] }) } }))
vi.mock('../../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm: confirmMock }) }))
vi.mock('../../../../composables/editor/useWorkspaceFileWriter', () => ({ useWorkspaceFileWriter: () => ({ writeFile: writeFileMock }) }))
vi.mock('../../../../services/template/templateService', () => ({ TemplateService: { listTemplates: listTemplatesMock, getTemplate: getTemplateMock } }))
vi.mock('../../../../composables/models/useModels', () => ({ useModels: () => ({ state: adminState }) }))

const INITIAL_STATE = adminState.value

import AutomationForm from '../../../../components/AgentIde/automation/AutomationForm.vue'
import { handOffDraft } from '../../../../composables/assistant/useDraftHandoff'

const PROPS = { workspaces: [{ id: 'ws' }], workspaceFiles: { ws: ['jobs/nightly.md', 'task.md'] } }
const AUTO = { id: 'ws/nightly', workspace: 'ws', name: 'nightly', task_file: 'task.md', strategy: 'persistent', trigger: 'interval', trigger_value: '1h', model: 'qwen' } as Automation

const mounted: VueWrapper[] = []
async function mountForm(editAutomation: Automation | null = null, automations: Automation[] = [], start?: { workspace?: string; playbook?: string; draft?: string }) {
  const router = createAppRouter(createMemoryHistory())
  await router.push(editAutomation ? '/automations/ws%2Fnightly/edit' : '/automations/new')
  const w = mount(AutomationForm, { props: { ...PROPS, editAutomation, automations, start }, global: { plugins: [router], stubs: { Icon: true } }, attachTo: document.body })
  mounted.push(w)
  await flushPromises()
  return w
}
// Controls are found by their visible label, as a user would.
const control = (w: VueWrapper, label: string) => w.get(`#${w.findAll('label').find((l) => l.text() === label)!.attributes('for')}`)
const chooseSchedule = (w: VueWrapper, kind: string) => w.get('[data-test="kind"]').setValue(kind)
const submitButton = (w: VueWrapper) => w.findAll('button').find((b) => /Create automation|Save changes/.test(b.text()))!

// Characterised against the old form first (plan D22), then updated to the
// grouped edit page: the create / update payloads are unchanged.
describe('AutomationForm', () => {
  beforeEach(() => {
    previewMock.mockReset().mockResolvedValue({ valid: true, timezone: 'UTC', next_runs: [] })
    confirmMock.mockReset().mockResolvedValue(true)
    writeFileMock.mockReset().mockResolvedValue('created')
    listTemplatesMock.mockReset().mockResolvedValue([{ id: 'brief', name: 'Brief', category: 'research' }])
    getTemplateMock.mockReset().mockResolvedValue({ id: 'brief', name: 'Brief', category: 'research', description: '', content: 'BRIEF TEXT' })
  })

  afterEach(() => {
    adminState.value = INITIAL_STATE
    mounted.splice(0).forEach((w) => w.unmount())
    document.body.innerHTML = ''
  })

  it('groups the form into Basics, Model & access, Delivery, Schedule and Review', async () => {
    const w = await mountForm()
    expect(w.findAll('h2').map((h) => h.text())).toEqual(['Basics', 'Model & access', 'Delivery', 'Schedule', 'Review'])
  })

  it('warns that a scheduled run on the workspace default or a local model starts the local model', async () => {
    const w = await mountForm()
    await control(w, 'Workspace').setValue('ws')
    await chooseSchedule(w, 'every')
    expect(w.get('[data-test="wake-notice"]').text()).toMatch(/default/i)
    await control(w, 'Connection').setValue('local')
    expect(w.get('[data-test="wake-notice"]').text()).toMatch(/start the local model/i)
    await chooseSchedule(w, 'manual')
    expect(w.find('[data-test="wake-notice"]').exists()).toBe(false)
  })

  it('offers nested task files of the chosen workspace', async () => {
    const w = await mountForm()
    await control(w, 'Workspace').setValue('ws')
    await flushPromises()
    const options = control(w, 'Task file').findAll('option').map((o) => o.attributes('value'))
    expect(options).toEqual(expect.arrayContaining(['jobs/nightly.md', 'task.md']))
  })

  it('sends the create payload once workspace, name, task file and trigger are set', async () => {
    const w = await mountForm()
    expect(submitButton(w).attributes('disabled')).toBeDefined()
    await control(w, 'Workspace').setValue('ws')
    await control(w, 'Name').setValue('nightly')
    await control(w, 'Task file').setValue('task.md')
    await chooseSchedule(w, 'manual')
    expect(w.get('[data-test="review"]').text()).toContain('Manual only')
    await w.get('form').trigger('submit')
    expect(w.emitted('create-automation')).toEqual([[
      'ws',
      { name: 'nightly', trigger: { type: 'manual', value: '' }, task_file: 'task.md', strategy: 'persistent', model: '', loop_strategy: '', network_grant: '', memory_mode: '', notify: null, skip_if_busy: false, journal: false, profile: '' },
    ]])
  })

  it('creates a weekday schedule from the picker without anyone writing cron', async () => {
    const w = await mountForm()
    await control(w, 'Workspace').setValue('ws')
    await control(w, 'Name').setValue('morning')
    await control(w, 'Task file').setValue('task.md')
    expect(submitButton(w).attributes('disabled')).toBeUndefined() // a new automation starts manual
    await chooseSchedule(w, 'weekdays')
    await w.get('input[type="time"]').setValue('08:30')
    expect(w.get('[data-test="review"]').text()).toContain('Every weekday at 08:30')
    await w.get('form').trigger('submit')
    expect((w.emitted('create-automation')![0] as unknown[])[1]).toMatchObject({ trigger: { type: 'cron', value: '30 8 * * 1-5' } })
  })

  it('will not save while the server says the schedule is not valid', async () => {
    previewMock.mockResolvedValue({ valid: false, error: 'invalid cron expression', timezone: 'UTC', next_runs: [] })
    vi.useFakeTimers()
    try {
      const w = await mountForm()
      await control(w, 'Workspace').setValue('ws')
      await control(w, 'Name').setValue('nightly')
      await control(w, 'Task file').setValue('task.md')
      await chooseSchedule(w, 'custom')
      await w.get('[data-test="custom"]').setValue('*/10 * * * * *')
      await vi.advanceTimersByTimeAsync(400)
      await flushPromises()
      expect(submitButton(w).attributes('disabled')).toBeDefined()
      expect(w.text()).toContain('The schedule is not valid.')
      await w.get('[data-test="custom"]').setValue('*/10 * * * *')
      previewMock.mockResolvedValue({ valid: true, timezone: 'UTC', next_runs: [] })
      await vi.advanceTimersByTimeAsync(400)
      await flushPromises()
      expect(submitButton(w).attributes('disabled')).toBeUndefined()
    } finally {
      vi.useRealTimers()
    }
  })

  it('will not save a weekly schedule with no day chosen', async () => {
    const w = await mountForm()
    await control(w, 'Workspace').setValue('ws')
    await control(w, 'Name').setValue('weekly')
    await control(w, 'Task file').setValue('task.md')
    await chooseSchedule(w, 'weekly')
    await w.findAll('input[type="checkbox"]').find((c) => c.attributes('aria-label') === 'Monday')!.setValue(false)
    expect(submitButton(w).attributes('disabled')).toBeDefined()
  })

  describe('writing the task in the form', () => {
    const newTask = (w: VueWrapper) => w.findAll('[role="radio"]').find((r) => r.text() === 'New task')!.trigger('click')
    const fillBasics = async (w: VueWrapper, name = 'morning') => {
      await control(w, 'Workspace').setValue('ws')
      await control(w, 'Name').setValue(name)
    }

    it('saves the text as <name>.md and creates the automation on that file', async () => {
      const w = await mountForm()
      await fillBasics(w)
      await newTask(w)
      await control(w, 'Task').setValue('Summarise the news.')
      expect(w.get('[data-test="review"]').text()).toContain('morning.md')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(writeFileMock).toHaveBeenCalledWith('ws', 'morning.md', 'Summarise the news.')
      expect((w.emitted('create-automation')![0] as unknown[])[1]).toMatchObject({ name: 'morning', task_file: 'morning.md' })
      expect(w.emitted('fetch-files')!.some((e) => e[0] === 'ws')).toBe(true)
    })

    it('starts from a playbook the user picks, and lets them edit the text', async () => {
      const w = await mountForm()
      await fillBasics(w)
      await newTask(w)
      await flushPromises()
      expect(listTemplatesMock).toHaveBeenCalled()
      await control(w, 'Start from a playbook').setValue('brief')
      await flushPromises()
      expect((control(w, 'Task').element as HTMLTextAreaElement).value).toBe('BRIEF TEXT')
      await control(w, 'Task').setValue('BRIEF TEXT for Tuesdays')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(writeFileMock).toHaveBeenCalledWith('ws', 'morning.md', 'BRIEF TEXT for Tuesdays')
    })

    it('applies the agent, network access and journal a playbook declares, and leaves them editable', async () => {
      listTemplatesMock.mockResolvedValue([{ id: 'network-audit', name: 'Network Audit', category: 'network' }])
      getTemplateMock.mockResolvedValue({ id: 'network-audit', name: 'Network Audit', category: 'network', description: '', content: 'AUDIT TEXT', defaults: { profile: 'research', network_grant: 'lan', journal: false, schedule: '0 2 * * *' } })
      const w = await mountForm(null, [], { workspace: 'ws', playbook: 'network-audit' })
      await flushPromises()
      expect((control(w, 'Agent').element as HTMLSelectElement).value).toBe('research')
      expect((control(w, 'Network access').element as HTMLSelectElement).value).toBe('lan')
      expect((control(w, 'Task').element as HTMLTextAreaElement).value).toBe('AUDIT TEXT')
      expect((w.get('[data-test="kind"]').element as HTMLSelectElement).value).toBe('daily')
      expect(w.get('input[type="time"]').element).toHaveProperty('value', '02:00')
      await control(w, 'Network access').setValue('none')
      expect((control(w, 'Network access').element as HTMLSelectElement).value).toBe('none')
    })

    it('keeps what the user wrote, and the playbook list back at its prompt, when replacing is declined', async () => {
      confirmMock.mockResolvedValue(false)
      const w = await mountForm()
      await fillBasics(w)
      await newTask(w)
      await flushPromises()
      await control(w, 'Task').setValue('my own task')
      await control(w, 'Start from a playbook').setValue('brief')
      await flushPromises()
      expect((control(w, 'Task').element as HTMLTextAreaElement).value).toBe('my own task')
      expect((control(w, 'Start from a playbook').element as HTMLSelectElement).value).toBe('')
    })

    it('will not save until the task has some text', async () => {
      const w = await mountForm()
      await fillBasics(w)
      await newTask(w)
      expect(submitButton(w).attributes('disabled')).toBeDefined()
      expect(w.text()).toContain('Write the task.')
    })

    it('creates once when the button is pressed twice while the file is being saved', async () => {
      let finish: (outcome: string) => void = () => {}
      writeFileMock.mockImplementation(() => new Promise((resolve) => (finish = resolve)))
      const w = await mountForm()
      await fillBasics(w)
      await newTask(w)
      await control(w, 'Task').setValue('text')
      await w.get('form').trigger('submit')
      await w.get('form').trigger('submit')
      finish('created')
      await flushPromises()
      expect(writeFileMock).toHaveBeenCalledTimes(1)
      expect(w.emitted('create-automation')).toHaveLength(1)
    })

    it('creates nothing when replacing an existing file is declined', async () => {
      writeFileMock.mockResolvedValue('cancelled')
      const w = await mountForm()
      await fillBasics(w)
      await newTask(w)
      await control(w, 'Task').setValue('text')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(w.emitted('create-automation')).toBeUndefined()
    })

    it('creates nothing when the file cannot be written', async () => {
      writeFileMock.mockRejectedValue(new Error('disk full'))
      const w = await mountForm()
      await fillBasics(w)
      await newTask(w)
      await control(w, 'Task').setValue('text')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(w.emitted('create-automation')).toBeUndefined()
    })

    it('still creates from an existing file, writing nothing', async () => {
      const w = await mountForm()
      await fillBasics(w)
      await control(w, 'Task file').setValue('task.md')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(writeFileMock).not.toHaveBeenCalled()
      expect((w.emitted('create-automation')![0] as unknown[])[1]).toMatchObject({ task_file: 'task.md' })
    })

    it('is offered when creating, not when editing', async () => {
      const w = await mountForm(AUTO)
      expect(w.findAll('[role="radio"]').some((r) => r.text() === 'New task')).toBe(false)
    })

    // A saved task file may belong to another automation, and an automation name is unique per workspace:
    // nothing is written until both are clear, or a failed create would leave another automation running new text.
    it('writes nothing when the name is already taken in that workspace', async () => {
      const w = await mountForm(null, [{ ...AUTO, name: 'morning' }])
      await fillBasics(w)
      await newTask(w)
      await control(w, 'Task').setValue('text')
      expect(submitButton(w).attributes('disabled')).toBeDefined()
      expect(w.text()).toContain('An automation named morning already exists in this workspace.')
      // Shown on the field the user just typed in, not only in the footer.
      expect(control(w, 'Name').attributes('aria-invalid')).toBe('true')
      expect(w.get('[role="alert"]').text()).toContain('already exists')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(writeFileMock).not.toHaveBeenCalled()
      expect(w.emitted('create-automation')).toBeUndefined()
    })

    it('does not overwrite the task file another automation runs', async () => {
      const w = await mountForm(null, [{ ...AUTO, name: 'other', task_file: 'morning.md' }])
      await fillBasics(w)
      await newTask(w)
      await control(w, 'Task').setValue('text')
      expect(submitButton(w).attributes('disabled')).toBeDefined()
      expect(w.text()).toContain('morning.md is already the task of "other"')
      expect(writeFileMock).not.toHaveBeenCalled()
    })

    it('allows the same name in a different workspace', async () => {
      const w = await mountForm(null, [{ ...AUTO, workspace: 'elsewhere', name: 'morning' }])
      await fillBasics(w)
      await newTask(w)
      await control(w, 'Task').setValue('text')
      expect(submitButton(w).attributes('disabled')).toBeUndefined()
    })

    // The view keeps one form instance across new and edit.
    it('does not write a task file when an automation is opened for edit after New task was chosen', async () => {
      const w = await mountForm()
      await fillBasics(w)
      await newTask(w)
      await control(w, 'Task').setValue('text')
      await w.setProps({ editAutomation: AUTO })
      await flushPromises()
      expect(w.findAll('[role="radio"]').some((r) => r.text() === 'New task')).toBe(false)
      expect(control(w, 'Task file').element.tagName).toBe('SELECT')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(writeFileMock).not.toHaveBeenCalled()
      expect((w.emitted('update-automation')![0] as unknown[])[2]).toMatchObject({ task_file: 'task.md' })
    })

    it('opens already set up from a playbook: workspace chosen, task filled, named after it', async () => {
      const w = await mountForm(null, [], { workspace: 'ws', playbook: 'brief' })
      await flushPromises()
      expect((control(w, 'Workspace').element as HTMLSelectElement).value).toBe('ws')
      expect((control(w, 'Name').element as HTMLInputElement).value).toBe('brief')
      expect((control(w, 'Task').element as HTMLTextAreaElement).value).toBe('BRIEF TEXT')
      expect(w.get('[data-test="review"]').text()).toContain('brief.md (new file)')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(writeFileMock).toHaveBeenCalledWith('ws', 'brief.md', 'BRIEF TEXT')
    })

    it('still opens, blank, when the playbook cannot be read', async () => {
      getTemplateMock.mockRejectedValue(new Error('gone'))
      const w = await mountForm(null, [], { workspace: 'ws', playbook: 'brief' })
      await flushPromises()
      expect((control(w, 'Task').element as HTMLTextAreaElement).value).toBe('')
      expect((control(w, 'Workspace').element as HTMLSelectElement).value).toBe('ws')
    })

    // "Change it" on the assistant's draft card: the form opens with the draft's own checked fields, and the automation it
    // creates is still limited to the tools the draft named (the card's "May use" line stays true).
    it('opens a draft from the chat already filled in, and keeps the draft\'s tools', async () => {
      const key = handOffDraft({ name: 'nightly-scan', task: 'Scan and report.', trigger: { type: 'cron', value: '0 2 * * *' }, tools: ['network_scan', 'network_findings'], workspace_id: 'ws' })
      const w = await mountForm(null, [], { workspace: 'ws', draft: key })
      expect((control(w, 'Workspace').element as HTMLSelectElement).value).toBe('ws')
      expect((control(w, 'Name').element as HTMLInputElement).value).toBe('nightly-scan')
      expect((control(w, 'Task').element as HTMLTextAreaElement).value).toBe('Scan and report.')
      const review = w.get('[data-test="review"]').text()
      expect(review).toContain('network_scan, network_findings')
      expect(review).toContain('nightly-scan.md (new file)')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect(writeFileMock).toHaveBeenCalledWith('ws', 'nightly-scan.md', 'Scan and report.')
      expect((w.emitted('create-automation')![0] as unknown[])[1]).toMatchObject({ name: 'nightly-scan', trigger: { type: 'cron', value: '0 2 * * *' }, allowed_tools: ['network_scan', 'network_findings'] })
    })

    it('opens a draft made from a chat with its network scope and the warnings it carries', async () => {
      const key = handOffDraft({ name: 'prices', task: 'Goal', trigger: { type: 'manual', value: '' }, tools: ['read_file'], notes: ['fetch_url failed at least once; check that step.'], network_grant: 'none', workspace_id: 'ws' })
      const w = await mountForm(null, [], { workspace: 'ws', draft: key })
      expect(w.get('[data-test="draft-notes"]').text()).toContain('fetch_url failed')
      expect((control(w, 'Network access').element as HTMLSelectElement).value).toBe('none')
    })

    it('opens blank when the draft is gone (the page was reloaded)', async () => {
      const w = await mountForm(null, [], { workspace: 'ws', draft: 'draft-gone' })
      expect((control(w, 'Name').element as HTMLInputElement).value).toBe('')
      expect(w.get('[data-test="review"]').text()).not.toContain('May use')
    })

    // The update replaces the whole automation, so a tool limit the form does not send back would be lost on every edit.
    it('keeps an automation\'s tool limit and recording when it is edited, and sends none for one without', async () => {
      const limited = await mountForm({ ...AUTO, allowed_tools: ['network_findings'] })
      expect(limited.get('[data-test="review"]').text()).toContain('network_findings')
      await limited.get('form').trigger('submit')
      await flushPromises()
      expect((limited.emitted('update-automation')![0] as unknown[])[2]).toMatchObject({ allowed_tools: ['network_findings'] })

      const recorded = await mountForm({ ...AUTO, recording_ref: 'rec-1' })
      await recorded.get('form').trigger('submit')
      await flushPromises()
      expect((recorded.emitted('update-automation')![0] as unknown[])[2]).toMatchObject({ recording_ref: 'rec-1' })

      const open = await mountForm(AUTO)
      await open.get('form').trigger('submit')
      await flushPromises()
      expect((open.emitted('update-automation')![0] as unknown[])[2]).not.toHaveProperty('allowed_tools')
      expect((open.emitted('update-automation')![0] as unknown[])[2]).not.toHaveProperty('recording_ref')
    })

    // Lifting the limit is the owner's click; the server asks for the passphrase when the edit is saved.
    it('lifts an automation\'s tool limit on request, and puts it back with Keep the limit', async () => {
      const w = await mountForm({ ...AUTO, allowed_tools: ['network_findings'] })
      expect(w.get('[data-test="tool-limit"]').text()).toContain('network_findings')
      await w.get('[data-test="lift-limit"]').trigger('click')
      expect(w.get('[data-test="tool-limit"]').text()).toContain('Saving asks for your passphrase')
      expect(w.get('[data-test="review"]').text()).toContain('Every tool')
      await w.get('[data-test="keep-limit"]').trigger('click')
      expect(w.get('[data-test="tool-limit"]').text()).toContain('network_findings')
      await w.get('[data-test="lift-limit"]').trigger('click')
      await w.get('form').trigger('submit')
      await flushPromises()
      expect((w.emitted('update-automation')![0] as unknown[])[2]).not.toHaveProperty('allowed_tools')
    })

    it('shows no tool-limit line for an automation without one', async () => {
      const w = await mountForm(AUTO)
      expect(w.find('[data-test="tool-limit"]').exists()).toBe(false)
    })

    it('ignores a playbook link when editing', async () => {
      const w = await mountForm(AUTO, [], { workspace: 'ws', playbook: 'brief' })
      await flushPromises()
      expect(listTemplatesMock).not.toHaveBeenCalled()
      expect(control(w, 'Task file').element.tagName).toBe('SELECT')
    })

    it('counts written text as unsaved changes', async () => {
      const w = await mountForm()
      await newTask(w)
      await control(w, 'Task').setValue('text')
      expect(w.text()).toContain('Unsaved changes')
    })
  })

  it('explains a name the server would reject, and does not send it', async () => {
    const w = await mountForm(AUTO)
    await control(w, 'Name').setValue('bad name!')
    await w.get('form').trigger('submit')
    expect(w.get('[role="alert"]').text()).toContain('letters, digits, dashes and underscores')
    expect(w.emitted('update-automation')).toBeUndefined()
  })

  it('sends the update payload with the old name when editing, and locks the workspace', async () => {
    const w = await mountForm(AUTO)
    expect(control(w, 'Workspace').attributes('disabled')).toBeDefined()
    await control(w, 'Name').setValue('nightly-v2')
    await w.get('form').trigger('submit')
    expect(w.emitted('update-automation')).toEqual([[
      'ws',
      'nightly',
      { name: 'nightly-v2', trigger: { type: 'interval', value: '1h' }, task_file: 'task.md', strategy: 'persistent', model: 'qwen', loop_strategy: '', network_grant: '', memory_mode: '', notify: null, skip_if_busy: false, journal: false, profile: '' },
    ]])
  })

  it('lets the operator override the memory default per automation, and shows it in the review', async () => {
    const w = await mountForm(AUTO)
    const memory = () => w.get('[role="radiogroup"][aria-label="Memory"]').findAll('[role="radio"]')
    expect(memory().map((r) => r.text())).toEqual(['Default (off)', 'On', 'Off'])
    await memory()[1]!.trigger('click')
    expect(w.get('[data-test="review"]').text()).toContain('On')
    await w.get('form').trigger('submit')
    const [, , payload] = w.emitted('update-automation')![0] as [string, string, { memory_mode: string }]
    expect(payload.memory_mode).toBe('on')
  })

  it('names the live global default in the memory control', async () => {
    adminState.value = { ...adminState.value!, config: { ...adminState.value!.config, memory: { assistant_hot: true, automation_hot: true } } } as AdminState
    const w = await mountForm(AUTO)
    expect(w.get('[role="radiogroup"][aria-label="Memory"]').findAll('[role="radio"]')[0]!.text()).toBe('Default (on)')
  })

  it('marks unsaved changes, and cancels', async () => {
    const w = await mountForm(AUTO)
    expect(w.text()).not.toContain('Unsaved changes')
    await control(w, 'Name').setValue('nightly-v2')
    expect(w.text()).toContain('Unsaved changes')
    await w.findAll('button').find((b) => b.text() === 'Cancel')!.trigger('click')
    expect(w.emitted('cancel')).toHaveLength(1)
  })
  describe('delivery', () => {
    const submitUpdate = async (w: VueWrapper) => {
      await w.get('form').trigger('submit')
      return (w.emitted('update-automation')![0] as [string, string, { notify: unknown; skip_if_busy: boolean }])[2]
    }

    it('offers the configured connectors, marking disabled ones, and sends nothing by default', async () => {
      const w = await mountForm(AUTO)
      const options = control(w, 'Send results to').findAll('option').map((o) => [o.attributes('value'), o.text()])
      expect(options).toEqual([['', "Don't send results"], ['my-telegram', 'my-telegram'], ['old-bot', 'old-bot (disabled)']])
      expect(w.text()).not.toContain('Skip items already reported')
      expect((await submitUpdate(w)).notify).toBeNull()
    })

    it('reveals the delivery options once a connector is chosen and sends them', async () => {
      const w = await mountForm(AUTO)
      await control(w, 'Send results to').setValue('my-telegram')
      await w.findAll('input[role="switch"]').find((i) => i.element.closest('label')?.textContent?.includes('Skip items already reported'))!.setValue(true)
      await control(w, 'Remember reported items for (days)').setValue('30')
      expect(w.get('[data-test="review"]').text()).toContain('my-telegram · skips repeats')
      expect((await submitUpdate(w)).notify).toEqual({ connector: 'my-telegram', dedup: true, dedup_days: 30, send_empty: false })
    })

    it('rejects a retention that is not a whole number and does not send', async () => {
      const w = await mountForm(AUTO)
      await control(w, 'Send results to').setValue('my-telegram')
      await w.findAll('input[role="switch"]').find((i) => i.element.closest('label')?.textContent?.includes('Skip items already reported'))!.setValue(true)
      await control(w, 'Remember reported items for (days)').setValue('soon')
      expect(w.text()).toContain('Enter a whole number of days')
      expect(submitButton(w).attributes('disabled')).toBeDefined()
      await w.get('form').trigger('submit')
      expect(w.emitted('update-automation')).toBeUndefined()
    })

    it('keeps a connector that is no longer configured selectable when editing', async () => {
      const w = await mountForm({ ...AUTO, notify: { connector: 'gone', dedup: true } })
      expect(control(w, 'Send results to').findAll('option').map((o) => o.text())).toContain('gone (not configured)')
      expect((control(w, 'Send results to').element as HTMLSelectElement).value).toBe('gone')
    })

    it('does not claim there are no connectors while the admin state is still loading', async () => {
      const original = adminState.value
      adminState.value = null
      const w = await mountForm(AUTO)
      expect(w.text()).not.toContain('No connectors yet')
      adminState.value = original
    })

    it('points to Settings when no connector exists yet', async () => {
      const original = adminState.value
      adminState.value = { ...original!, config: { providers: {} } } as unknown as AdminState
      const w = await mountForm(AUTO)
      expect(w.text()).toContain('No connectors yet')
      expect(w.get('a[href*="communication"]').text()).toContain('Settings')
      adminState.value = original
    })
  })

  describe('skip when busy', () => {
    it('is offered for scheduled runs only, and sent when switched on', async () => {
      const w = await mountForm(AUTO)
      const toggle = () => w.findAll('input[role="switch"]').find((i) => i.element.closest('label')?.textContent?.includes('Skip a run if the model is busy'))
      await toggle()!.setValue(true)
      expect(w.get('[data-test="review"]').text()).toContain('Skips the run')
      await w.get('form').trigger('submit')
      expect((w.emitted('update-automation')![0] as unknown[])[2]).toMatchObject({ skip_if_busy: true })

      await chooseSchedule(w, 'manual')
      expect(toggle()).toBeUndefined()
      expect(w.get('[data-test="review"]').text()).toContain('Waits its turn')
    })

    it('never sends skip_if_busy for a manual automation, even if it was switched on before', async () => {
      const w = await mountForm({ ...AUTO, skip_if_busy: true })
      await chooseSchedule(w, 'manual')
      await w.get('form').trigger('submit')
      expect((w.emitted('update-automation')![0] as unknown[])[2]).toMatchObject({ skip_if_busy: false })
    })
  })

  describe('learning journal', () => {
    const toggle = (w: VueWrapper) => w.findAll('input[role="switch"]').find((i) => i.element.closest('label')?.textContent?.includes('Keep a journal between runs'))!

    it('is off by default and sent when switched on', async () => {
      const w = await mountForm(AUTO)
      expect((toggle(w).element as HTMLInputElement).checked).toBe(false)
      expect(w.get('[data-test="review"]').text()).toContain('Journal')
      await toggle(w).setValue(true)
      await w.get('form').trigger('submit')
      expect((w.emitted('update-automation')![0] as unknown[])[2]).toMatchObject({ journal: true })
    })

    it('shows an automation that already keeps a journal as on', async () => {
      const w = await mountForm({ ...AUTO, journal: true })
      expect((toggle(w).element as HTMLInputElement).checked).toBe(true)
    })
  })

  describe('profile', () => {
    const profileField = (w: VueWrapper) => w.get('select option[value="research"]').element.closest('select') as HTMLSelectElement

    it('offers the default (named) and every profile, and says what the choice is for', async () => {
      const w = await mountForm(AUTO)
      await flushPromises()
      const select = profileField(w)
      expect(Array.from(select.options).map((o) => o.textContent)).toEqual(['Default (Task runner)', 'Research', 'Task runner', 'Security auditor'])
      expect(select.value).toBe('')
      expect(w.text()).toContain('Runs unattended.')
    })

    it('is sent with the automation, and shows in the review', async () => {
      const w = await mountForm(AUTO)
      await flushPromises()
      const select = profileField(w)
      select.value = 'research'
      select.dispatchEvent(new Event('change'))
      await flushPromises()
      expect(w.get('[data-test="review"]').text()).toContain('Research')
      await w.get('form').trigger('submit')
      expect((w.emitted('update-automation')![0] as unknown[])[2]).toMatchObject({ profile: 'research' })
    })

    describe('network audit settings', () => {
      const choose = async (w: VueWrapper, id: string) => {
        const select = profileField(w)
        select.value = id
        select.dispatchEvent(new Event('change'))
        await flushPromises()
      }

      it('are offered for the Security auditor only, in two plain choices (Advanced adds the networks and ports)', async () => {
        const w = await mountForm(AUTO)
        await flushPromises()
        expect(w.find('[data-test="scan-settings"]').exists()).toBe(false)
        await choose(w, 'security-auditor')
        const panel = w.get('[data-test="scan-settings"]')
        expect(panel.text()).toContain('How thoroughly')
        expect(panel.text()).toContain('Check for common weak settings')
        expect(panel.text()).not.toContain('Networks to scan')
        expect(w.get('[data-test="scan-summary"]').findAll('[data-test="scan-tag"]').map((t) => t.text())).toEqual(['Thorough scan', 'Safe checks on'])
        expect(w.get('[data-test="scan-summary"]').text()).toContain('Every allowed network')
        await panel.findAll('button[role="radio"]').find((b) => b.text() === 'Advanced')!.trigger('click')
        expect(panel.text()).toContain('Networks to scan')
        expect(panel.text()).toContain('Ports')
      })

      it('are sent with the audit, and nothing is sent for another agent', async () => {
        const w = await mountForm(AUTO)
        await flushPromises()
        await choose(w, 'security-auditor')
        await w.get('[data-test="scan-settings"] select').setValue('quick')
        await w.get('[data-test="scan-settings"]').findAll('button[role="radio"]').find((b) => b.text() === 'Advanced')!.trigger('click')
        await w.get('[data-test="scan-settings"] input[type="text"]').setValue('192.168.1.0/24, 192.168.1.5')
        expect(w.get('[data-test="review"]').text()).toContain('Quick scan')
        await w.get('form').trigger('submit')
        expect((w.emitted('update-automation')![0] as unknown[])[2]).toMatchObject({
          profile: 'security-auditor', scan: { targets: ['192.168.1.0/24', '192.168.1.5'], depth: 'quick', checks: true },
        })
        const other = await mountForm(AUTO)
        await other.get('form').trigger('submit')
        expect((other.emitted('update-automation')![0] as unknown[])[2]).not.toHaveProperty('scan')
      })

      it('start from what the playbook declares', async () => {
        listTemplatesMock.mockResolvedValue([{ id: 'network-audit', name: 'Network Audit', category: 'network' }])
        getTemplateMock.mockResolvedValue({ id: 'network-audit', name: 'Network Audit', category: 'network', description: '', content: 'AUDIT TEXT', defaults: { profile: 'security-auditor', scan: { depth: 'quick', checks: false } } })
        const w = await mountForm(null, [], { workspace: 'ws', playbook: 'network-audit' })
        await flushPromises()
        expect((w.get('[data-test="scan-settings"] select').element as HTMLSelectElement).value).toBe('quick')
        expect(w.get('[data-test="scan-summary"]').text()).toContain('Checks off')
      })
    })

    it('keeps a saved profile that no longer exists visible, so it can be replaced', async () => {
      const w = await mountForm({ ...AUTO, profile: 'deleted-file' })
      await flushPromises()
      const select = w.get('select option[value="deleted-file"]').element.closest('select') as HTMLSelectElement
      expect(select.value).toBe('deleted-file')
      expect(Array.from(select.options).map((o) => o.textContent)).toContain('deleted-file (not found)')
    })

    it('shows the profile an automation already has', async () => {
      const w = await mountForm({ ...AUTO, profile: 'research' })
      await flushPromises()
      expect(profileField(w).value).toBe('research')
    })
  })
})
