import { API_ENDPOINTS } from '../../constants/api'
import type { FolderGrant, GrantPlan, GrantsState } from '../../types/grants'
import { get, post, put } from '../httpClient'

/** A workspace's granted folders. Only `save` can widen, and it asks for the passphrase (the server's step-up). */
export const GrantsService = {
  get: (workspace: string): Promise<GrantsState> =>
    get<GrantsState>(`${API_ENDPOINTS.grants}?${new URLSearchParams({ workspace })}`),

  preview: (workspace: string, grants: FolderGrant[]): Promise<GrantPlan> =>
    post<GrantPlan>(API_ENDPOINTS.grantsPreview, { workspace, grants }),

  save: (workspace: string, grants: FolderGrant[]): Promise<GrantsState> =>
    put<GrantsState>(API_ENDPOINTS.grants, { workspace, grants }),

  /** Removing a folder or turning write into read: no passphrase. */
  narrow: (workspace: string, grants: FolderGrant[]): Promise<GrantsState> =>
    post<GrantsState>(API_ENDPOINTS.grantsNarrow, { workspace, grants }),
}
