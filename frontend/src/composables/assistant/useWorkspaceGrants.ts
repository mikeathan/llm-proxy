import { ref, type Ref } from 'vue'
import { useExternalAccess } from './useExternalAccess'
import { GrantsService } from '../../services/admin/grantsService'
import { errorMessage } from '../../utils/errors'
import type { FolderGrant, GrantMode, GrantPlan, GrantsMoved } from '../../types/grants'

/**
 * A workspace's granted folders. Adding a folder or letting the assistant change one is previewed first and saved through the route that asks
 * for the passphrase; removing a folder or turning write into read needs none.
 */
export function useWorkspaceGrants(workspaceId: Readonly<Ref<string>>) {
  const grants = ref<FolderGrant[]>([])
  const platform = ref('')
  const moved = ref<GrantsMoved | null>(null)
  const loading = ref(true)
  const busy = ref(false)
  const error = ref('')
  const plan = ref<GrantPlan | null>(null)
  const externalAccess = useExternalAccess()

  const apply = (state: { grants: FolderGrant[]; platform: string; moved?: GrantsMoved }) => {
    grants.value = state.grants ?? []
    platform.value = state.platform
    moved.value = state.moved ?? null
    externalAccess.setGranted(workspaceId.value, grants.value.length > 0)
  }

  async function load(): Promise<void> {
    loading.value = true
    error.value = ''
    try {
      apply(await GrantsService.get(workspaceId.value))
    } catch (err) {
      error.value = errorMessage(err, 'The granted folders could not be loaded.')
    } finally {
      loading.value = false
    }
  }

  async function run(action: () => Promise<void>): Promise<boolean> {
    busy.value = true
    error.value = ''
    try {
      await action()
      return true
    } catch (err) {
      error.value = errorMessage(err, 'The change was not saved.')
      return false
    } finally {
      busy.value = false
    }
  }

  const withFolder = (path: string, mode: GrantMode): FolderGrant[] => [...grants.value, { path, mode }]

  /** What adding the folder would do, without changing anything. */
  const previewAdd = (path: string, mode: GrantMode) =>
    run(async () => {
      plan.value = await GrantsService.preview(workspaceId.value, withFolder(path.trim(), mode))
    })

  const add = (path: string, mode: GrantMode) =>
    run(async () => {
      apply(await GrantsService.save(workspaceId.value, withFolder(path.trim(), mode)))
      plan.value = null
    })

  const allowChanges = (path: string) =>
    run(async () => {
      apply(await GrantsService.save(workspaceId.value, grants.value.map((g) => (g.path === path ? { ...g, mode: 'write' as const } : g))))
    })

  const makeReadOnly = (path: string) =>
    run(async () => {
      apply(await GrantsService.narrow(workspaceId.value, grants.value.map((g) => (g.path === path ? { ...g, mode: 'read' as const } : g))))
    })

  const remove = (path: string) =>
    run(async () => {
      apply(await GrantsService.narrow(workspaceId.value, grants.value.filter((g) => g.path !== path)))
    })

  const cancelPlan = () => {
    plan.value = null
  }

  return { grants, platform, moved, loading, busy, error, plan, load, previewAdd, add, allowChanges, makeReadOnly, remove, cancelPlan }
}
