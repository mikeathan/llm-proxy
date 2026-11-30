/** What the owner could grant to let a refused tool call go through (backend models.SetupKind). */
export type SetupKind = 'scan_range' | 'folder'

/** The live event payload (backend assistant.SetupNeededPayload): typed data from the tool's refusal, never the model's own words. */
export interface SetupNeededPayload {
  kind: SetupKind
  /** A canonical block such as 10.0.0.0/24, or for a folder the real folder the server found; absent when the request named nothing that could be added. */
  target?: string
  /** What a folder card asks for; absent for a scan range. */
  mode?: 'read' | 'write'
  workspace_id: string
}

/** One card offered in a conversation. */
export interface SetupCard extends SetupNeededPayload {
  /** Stable for the same conversation, kind and block, so a replayed event is the same card. */
  key: string
  conversationId: string
}

/** One new block a preview lists, with how many addresses it holds. */
export interface ScopePreviewBlock {
  cidr: string
  hosts: number
}

/** What adding one block to the scan ranges would do (POST /admin/api/netaudit/scope/preview). It changes nothing. */
export interface ScopePreview {
  ranges: string[]
  added: ScopePreviewBlock[]
  widens: boolean
  /** Why the block can never be added; absent when it can. */
  refused?: string
}

/** Where a scan-range card stands. */
export type SetupState = 'loading' | 'offered' | 'refused' | 'added' | 'scanning-off' | 'error'

/** Where a folder card stands: already allowed (a replayed card, or granted since), offered, refused for good, or failed to load. */
export type FolderSetupState = 'loading' | 'offered' | 'refused' | 'added' | 'error'
