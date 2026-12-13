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

/** The live event payload of a checked draft (backend assistant.DraftReadyPayload): the tool's own draft, never the model's words. */
export interface DraftReadyPayload {
  name: string
  task: string
  trigger: { type: 'cron' | 'interval' | 'manual' | 'file'; value: string }
  tools: string[]
  notes?: string[]
  /** The network scope the draft asks for; absent follows the workspace (a draft card never sets it). */
  network_grant?: string
  workspace_id: string
}

/** One follow-up offered after a capability chat (backend models.NextStep): the chip's words, and what a tap puts in the message box. */
export interface NextStep {
  label: string
  prompt: string
}

/** The live event payload (backend assistant.NextStepsPayload): steps the server wrote from the model's checked picks (ADR-0095), never the model's words.
 * `pending` marks the first of a pick's two events: steps are coming. The second carries the steps, or none (`steps` may be null). */
export interface NextStepsPayload {
  steps: NextStep[] | null
  pending?: boolean
  workspace_id: string
}

/** One draft offered in a conversation. */
export interface DraftCard extends DraftReadyPayload {
  /** Stable for the same conversation and name, so a replayed event is the same card. */
  key: string
  conversationId: string
  /** The owner saved it: the automation exists, and a later draft of the same name no longer replaces this card. */
  saved?: boolean
}

/** Where a draft card stands. */
export type DraftState = 'offered' | 'saving' | 'saved' | 'error'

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

/** The draft POST …/automation-draft returns (backend automationDraftResponse): a proposal, nothing is saved. */
export interface AutomationDraftResponse {
  name: string
  task_file_path: string
  task_content: string
  allowed_tools: string[]
  network_grant: string
  suggested_trigger: 'daily' | 'file' | 'manual'
  /** The folder pattern of a suggested file trigger. */
  suggested_value?: string
  warnings: string[]
}
