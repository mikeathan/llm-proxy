import { ref, watch, type Ref } from 'vue'
import { CapabilityService } from '../../services/admin/capabilityService'
import { errorMessage } from '../../utils/errors'
import type { CapabilityPanel } from '../../types/capabilities'

const LOAD_ERROR = 'What the assistant can do could not be loaded.'

/**
 * What the assistant can do in this workspace. It is fetched only while something shows it (`wanted`: the home screen or the open
 * sheet), and again each time it becomes wanted, so a grant made meanwhile (a folder, a scan range) is never shown stale. `load` asks
 * again on demand, but a read already on its way for the same workspace and profile is shared, not sent twice (the home screen and the
 * sheet opened over it). It follows the agent profile the chat runs with. A late answer for a workspace the chat has left is dropped.
 */
export function useCapabilityPanel(workspaceId: Readonly<Ref<string>>, wanted: Readonly<Ref<boolean>>, profileId: Readonly<Ref<string>> = ref('')) {
  const panel = ref<CapabilityPanel | null>(null)
  const loading = ref(false)
  const error = ref('')
  let latest = 0
  let inflight: { key: string; done: Promise<void> } | null = null

  function load(): Promise<void> {
    // Both ids are validated names, so a bar never appears in either.
    const key = `${workspaceId.value}|${profileId.value}`
    if (inflight?.key === key) return inflight.done
    const done = read().finally(() => {
      if (inflight?.done === done) inflight = null
    })
    inflight = { key, done }
    return done
  }

  async function read(): Promise<void> {
    const mine = ++latest
    loading.value = true
    error.value = ''
    try {
      const next = await CapabilityService.get(workspaceId.value, profileId.value)
      if (mine === latest) panel.value = next
    } catch (err) {
      if (mine === latest) error.value = errorMessage(err, LOAD_ERROR)
    } finally {
      if (mine === latest) loading.value = false
    }
  }

  watch(workspaceId, () => {
    latest++
    inflight = null
    panel.value = null
    error.value = ''
    loading.value = false
    if (wanted.value) void load()
  })
  // A different agent profile hides different tools, so the panel is read again for it.
  watch(profileId, () => { if (wanted.value) void load() })
  watch(wanted, (now) => { if (now) void load() }, { immediate: true })

  return { panel, loading, error, load }
}
