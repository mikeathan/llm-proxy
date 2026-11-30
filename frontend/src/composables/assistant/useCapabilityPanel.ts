import { ref, watch, type Ref } from 'vue'
import { CapabilityService } from '../../services/admin/capabilityService'
import { errorMessage } from '../../utils/errors'
import type { CapabilityPanel } from '../../types/capabilities'

const LOAD_ERROR = 'What the assistant can do could not be loaded.'

/**
 * What the assistant can do in this workspace. Loaded when the workspace changes and again whenever `load` is called (the sheet
 * does when it opens, since a grant made meanwhile changes the answer). A late answer for a workspace the chat has left is dropped.
 */
export function useCapabilityPanel(workspaceId: Readonly<Ref<string>>) {
  const panel = ref<CapabilityPanel | null>(null)
  const loading = ref(false)
  const error = ref('')
  let latest = 0

  async function load(): Promise<void> {
    const mine = ++latest
    loading.value = true
    error.value = ''
    try {
      const next = await CapabilityService.get(workspaceId.value)
      if (mine === latest) panel.value = next
    } catch (err) {
      if (mine === latest) error.value = errorMessage(err, LOAD_ERROR)
    } finally {
      if (mine === latest) loading.value = false
    }
  }

  watch(workspaceId, () => {
    panel.value = null
    void load()
  }, { immediate: true })

  return { panel, loading, error, load }
}
