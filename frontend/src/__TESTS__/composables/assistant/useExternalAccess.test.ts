import { describe, expect, it, vi, beforeEach } from 'vitest'
import { ref } from 'vue'

const dispatcher = vi.hoisted(() => ({ getAllWorkspaceConfigs: vi.fn() }))
vi.mock('../../../services/automation/dispatcherService', () => ({ DispatcherService: dispatcher }))
const grantsService = vi.hoisted(() => ({ get: vi.fn(), preview: vi.fn(), save: vi.fn(), narrow: vi.fn() }))
vi.mock('../../../services/admin/grantsService', () => ({ GrantsService: grantsService }))

import { useExternalAccess } from '../../../composables/assistant/useExternalAccess'
import { useWorkspaceGrants } from '../../../composables/assistant/useWorkspaceGrants'

const PLATFORM = 'p'

describe('useExternalAccess', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useExternalAccess().replace({})
  })

  it('reads which workspaces have granted folders from their configs', async () => {
    dispatcher.getAllWorkspaceConfigs.mockResolvedValue({ a: { granted_folders: ['/x'] }, b: { granted_folders: [] }, c: {} })
    const access = useExternalAccess()
    await access.refresh()
    expect(access.flags.value).toEqual({ a: true })
  })

  it('shows the tag as soon as a folder is granted and hides it when the last one is removed, with no refresh', async () => {
    const access = useExternalAccess()
    const grants = useWorkspaceGrants(ref('ws'))
    grantsService.get.mockResolvedValue({ grants: [{ path: '/x', mode: 'read' }], platform: PLATFORM })
    await grants.load()
    expect(access.flags.value.ws).toBe(true)

    grantsService.narrow.mockResolvedValue({ grants: [], platform: PLATFORM })
    await grants.remove('/x')
    expect(access.flags.value.ws).toBeUndefined()
    expect(dispatcher.getAllWorkspaceConfigs).not.toHaveBeenCalled()

    grantsService.save.mockResolvedValue({ grants: [{ path: '/y', mode: 'read' }], platform: PLATFORM })
    await grants.add('/y', 'read')
    expect(access.flags.value.ws).toBe(true)
  })
})
