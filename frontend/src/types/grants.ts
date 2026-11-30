/** A folder the owner granted to a workspace's assistant beyond the workspace itself (ADR-0094). */
export type GrantMode = 'read' | 'write'

export interface FolderGrant {
  path: string
  mode: GrantMode
}

/** What a requested list does to the stored one, folder by folder. */
export type GrantChange = 'added' | 'widened' | 'narrowed' | 'unchanged' | 'removed'

export interface GrantVerdict extends FolderGrant {
  change: GrantChange
  /** Why the folder can never be granted; absent when it can. */
  refused?: string
}

export interface GrantPlan {
  verdicts: GrantVerdict[]
  /** Adding a folder or letting the assistant change one: only this needs the passphrase. */
  widens: boolean
  refused: boolean
}

/** The notice of the one-time move from the two old folder lists. */
export interface GrantsMoved {
  moved: { workspace: string; path: string; mode?: GrantMode }[]
  dropped: { workspace: string; path: string; reason?: string }[]
}

export interface GrantsState {
  grants: FolderGrant[]
  /** What a grant is on this computer, in words (never called a jail where it is not one). */
  platform: string
  moved?: GrantsMoved
}
