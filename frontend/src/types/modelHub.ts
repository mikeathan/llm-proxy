import type { AvailableModel } from './model'

// Models · Find models: the models on Hugging Face and their downloads into the model folder (backend internal/core/modelhub).

export const MODEL_HUB_SORTS = ['downloads', 'trending', 'updated'] as const
export type ModelHubSort = (typeof MODEL_HUB_SORTS)[number]

/** What a model is for. chat and vision hold a conversation here; the others need another program, except embed. */
export const HUB_KINDS = ['chat', 'vision', 'transcribe', 'speak', 'image', 'video', 'embed'] as const
export type HubKind = (typeof HUB_KINDS)[number]

/** gpu and memory are what this computer can hold; the others are bands of parameters (backend modelhub.Size). */
export const HUB_SIZES = ['gpu', 'memory', 'small', 'medium', 'large', 'huge'] as const
export type HubSize = (typeof HUB_SIZES)[number]

/** What Find models asks for. open leaves out the models that need an account; '' sets no condition. */
export interface ModelHubSearch {
  q: string
  sort: ModelHubSort
  limit: number
  open: boolean
  kind: HubKind | ''
  size: HubSize | ''
}

/** How much of the original a file keeps, judged by its size per parameter; '' when it cannot be worked out. */
export type ModelQuality = 'low' | 'fair' | 'good' | 'high' | 'full'
/** Whether it runs on this computer: from the graphics memory, partly from the main memory, or not at all. */
export type ModelFit = 'gpu' | 'shared' | 'too_big'

export interface HubModel {
  /** "owner/name" */
  id: string
  downloads: number
  likes: number
  updated_at: string
  /** The publisher asks people to accept terms on Hugging Face first; HubModelDetails.access says whether the connected account has. */
  gated?: boolean
  parameters?: number
  architecture?: string
  context_length?: number
  task?: string
  license?: string
  url: string
  kind?: HubKind
  tools?: boolean
  thinking?: boolean
  /** An estimate of the usual 4-bit file, and whether that runs here. */
  about_bytes?: number
  fit?: ModelFit
}

export interface HubFound {
  models: HubModel[]
  more: boolean
}

/** Whether downloads leave room for the other devices on the network, and how fast they then go at most. */
export interface DownloadSpeed {
  gentle: boolean
  gentle_bytes_per_second: number
}

export interface HubChoice {
  id: string
  /** The publisher's own short name for the file, such as Q4_K_M. */
  label: string
  files: { path: string; size_bytes: number }[]
  size_bytes: number
  /** About how much memory it takes when it runs. */
  need_bytes?: number
  quality?: ModelQuality
  fit?: ModelFit
  recommended?: boolean
  /** A part another model uses (vision, draft), not a model by itself. */
  helper?: boolean
  downloaded?: boolean
}

/** Whether the files can be fetched: freely, or not yet because no account is connected, its terms are not accepted, or its token is refused. */
export type HubAccess = 'open' | 'sign_in' | 'terms' | 'token'

export interface HubAccountStatus {
  connected: boolean
  name?: string
  /** Hugging Face does not accept the saved token any more. */
  refused?: boolean
}

export interface HubModelDetails extends HubModel {
  revision: string
  access: HubAccess
  choices: HubChoice[]
}

export type ModelFolderState = 'ready' | 'unset' | 'missing' | 'read_only' | 'denied'

export interface ModelFolder {
  path: string
  state: ModelFolderState
  free_bytes: number
}

export interface ModelMemory {
  gpu_bytes: number
  shared_bytes: number
}

export interface ModelHubOverview {
  folder: ModelFolder
  memory: ModelMemory
  /** The most parameters whose usual 4-bit file this computer holds; 0 is none or not known. */
  limits?: { gpu_parameters: number; shared_parameters: number }
  /** The account the service runs as. */
  account?: string
}

export type ModelDownloadState = 'queued' | 'running' | 'checking' | 'stopped' | 'failed' | 'done'

export interface ModelDownload {
  id: string
  repo: string
  label: string
  helper?: boolean
  state: ModelDownloadState
  reason?: string
  path: string
  size_bytes: number
  held_bytes: number
  bytes_per_second?: number
  added_at: string
}

/** A finished download's file, in the shape of a file found in the model folder. */
export type DownloadedModelFile = AvailableModel
