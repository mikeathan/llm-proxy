import type { AvailableModel } from './model'

// Models · Find models: the models on Hugging Face and their downloads into the model folder (backend internal/core/modelhub).

export const MODEL_HUB_SORTS = ['downloads', 'trending', 'updated'] as const
export type ModelHubSort = (typeof MODEL_HUB_SORTS)[number]

/** What Find models asks for. open leaves out the models that need an account. */
export interface ModelHubSearch {
  q: string
  sort: ModelHubSort
  limit: number
  open: boolean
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
