import { ref, type Ref } from 'vue'
import { DispatcherService } from '../../services/automation/dispatcherService'
import { useWorkspaceFileWriter } from '../editor/useWorkspaceFileWriter'
import { taskFileName } from '../automation/useTaskAuthoring'
import { errorMessage } from '../../utils/errors'
import type { AutomationPayload } from '../../types/automation'
import type { DraftReadyPayload, DraftState } from '../../types/setup'

/**
 * One draft card's Save. It does what the Automations page does, with the draft's own checked fields: the task is written as <name>.md
 * (the page's writer asks before replacing a file) and the automation is created through the same route. It first checks the name is free,
 * so a taken name leaves no task file written. The tools the draft named become the automation's allowed tools: the card's "May use" line
 * is then true. Only this button saves; nothing here runs on its own.
 */
export function useDraftSetup(draft: Readonly<Ref<DraftReadyPayload>>) {
  const state = ref<DraftState>('offered')
  const message = ref('')
  const { writeFile } = useWorkspaceFileWriter()

  async function save(): Promise<void> {
    if (state.value === 'saving' || state.value === 'saved') return
    const d = draft.value
    state.value = 'saving'
    message.value = ''
    try {
      const taken = (await DispatcherService.listAutomations()).some((a) => a.workspace === d.workspace_id && a.name === d.name)
      if (taken) {
        message.value = `An automation named ${d.name} already exists in this workspace. Ask for a different name.`
        state.value = 'error'
        return
      }
      const file = taskFileName(d.name)
      if ((await writeFile(d.workspace_id, file, d.task)) === 'cancelled') {
        state.value = 'offered'
        return
      }
      const payload: AutomationPayload = {
        name: d.name,
        trigger: { type: d.trigger.type, value: d.trigger.value },
        task_file: file,
        strategy: 'persistent',
        model: '',
        loop_strategy: '',
        network_grant: '',
        memory_mode: '',
        notify: null,
        skip_if_busy: false,
        journal: false,
        profile: '',
        allowed_tools: d.tools,
      }
      await DispatcherService.createAutomation(d.workspace_id, payload)
      state.value = 'saved'
    } catch (err) {
      message.value = errorMessage(err, 'The automation could not be saved.')
      state.value = 'error'
    }
  }

  async function runNow(): Promise<void> {
    try {
      await DispatcherService.triggerAutomation(draft.value.workspace_id, draft.value.name)
    } catch (err) {
      message.value = errorMessage(err, 'The run could not be started.')
    }
  }

  return { state, message, save, runNow }
}
