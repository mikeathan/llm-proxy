import { ref, readonly } from 'vue'
import { DispatcherService } from '../../services/automation/dispatcherService'

// Which workspaces have granted folders (the "External access" tag). One list for the whole page: the workspace list and the
// workspace header read it, the granted-folders panel writes it after every change, so the tag follows an add or a remove at
// once instead of waiting for a reload. Shared on purpose: the panel and the tag are far apart in the component tree.
const flags = ref<Record<string, boolean>>({})

function replace(next: Record<string, boolean>): void {
  flags.value = next
}

/** Records whether a workspace has any granted folder now. */
function setGranted(workspaceId: string, any: boolean): void {
  const { [workspaceId]: _removed, ...rest } = flags.value
  flags.value = any ? { ...rest, [workspaceId]: true } : rest
}

/** Reads every workspace's config; the granted folders are the saved list the grants route keeps current. */
async function refresh(): Promise<void> {
  const configs = await DispatcherService.getAllWorkspaceConfigs()
  const next: Record<string, boolean> = {}
  for (const [id, cfg] of Object.entries(configs)) {
    const folders: unknown = cfg?.granted_folders
    if (Array.isArray(folders) && folders.length > 0) next[id] = true
  }
  replace(next)
}

export function useExternalAccess() {
  return { flags: readonly(flags), refresh, setGranted, replace }
}
