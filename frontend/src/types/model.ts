// LLM Model related types
import type { ProviderType } from './admin'
import type { BannerAction, BannerSeverity, StatusState } from './ui'
export interface ActiveModel {
  name: string
  provider: ProviderType
  endpoint: string
  port: number
  ready: boolean
  started_at: string
  last_used_at: string
}

export interface ProviderConfig {
  api_key?: string
  api_key_name?: string
  base_url?: string
  project_id?: string
  region?: string
  internal_credit_weight?: number
}

// Workload class as computed by the backend (single authority): local workloads
// derive max_tokens/context_budget from serving n_ctx; cloud workloads are
// editable and prefilled from published capabilities.
export type WorkloadClass = 'local' | 'cloud' | ''

// The agent loop archetype selector. Values mirror the backend
// models.LoopStrategy enum; '' = provider default (react). The UI option list is
// backend-driven (config.loop_strategy_options) and may carry future values not
// in this union — those are handled as raw values by loopStrategyOptions().
export type LoopStrategy = 'react' | 'plan_execute' | 'evaluator_optimizer' | ''

// The known, copy-backed loop-strategy values ('' excluded — it maps to react's
// copy at render time).
export type LoopStrategyOptionKey = Exclude<LoopStrategy, ''>

// One dropdown option for the loop-strategy select. The option list is built
// from the backend-surfaced names (config.loop_strategy_options) by
// loopStrategyOptions(); unknown future values carry the raw value as label.
export interface LoopStrategyOption {
  value: string
  label: string
  description: string
}

// The agent-tuning + safety-timeout fields edited by ModelTuningFields.vue.
// All fields optional so both the add-form ModelForm and the edit
// Partial<Model> satisfy it; omitted fields mean "use provider default".
export interface TuningFields {
  max_steps?: number
  context_budget?: number
  max_tokens?: number
  reasoning_budget?: number
  reasoning_enabled?: boolean
  temperature?: number
  timeout_minutes?: number
  tool_call_format?: string
  prefill?: boolean
  tool_timeout_seconds?: number
  filesystem_tool_timeout_seconds?: number
  max_plan_duration_minutes?: number
  max_plan_steps?: number
  guardrail_timeout_seconds?: number
  guardrail_timeout_behavior?: string
  guardrail_approval_timeout_seconds?: number
  loop_strategy?: LoopStrategy
}

export interface Model {
  name: string
  provider: ProviderType
  workload_class?: WorkloadClass
  model_id?: string
  filename?: string
  resolved_path?: string
  /** The file's full path, sent when adding a file found in a subfolder; the server otherwise looks in the model folder itself. */
  path?: string
  args?: string[]
  /** The arguments are the engine's default ones; the model has none of its own. */
  default_args?: boolean
  /** The window a local model is started with (its arguments), as opposed to what it was trained for. */
  serving_context?: number
  port?: number
  endpoint: string
  active: boolean
  ready: boolean
  provider_config?: ProviderConfig
  metadata?: ModelMetadata
  prefill?: boolean
  reasoning_enabled?: boolean
  max_steps?: number
  context_budget?: number
  max_tokens?: number
  temperature?: number
  reasoning_budget?: number
  slot_timeout?: number
  timeout_minutes?: number
  tool_call_format?: string
  tool_timeout_seconds?: number
  filesystem_tool_timeout_seconds?: number
  max_plan_duration_minutes?: number
  max_plan_steps?: number
  guardrail_timeout_seconds?: number
  guardrail_timeout_behavior?: string
  guardrail_approval_timeout_seconds?: number
  loop_strategy?: LoopStrategy
  /** A local model whose window is under 16384 tokens: its chats are offered the core tools only (the server decides). */
  small_window?: boolean
}

export interface ModelMetadata {
  name: string
  architecture: string
  context_length: number
  parameters: number
  quantization: string
  author?: string
  description?: string
}

export interface AvailableModel {
  name: string
  filename: string
  resolved_path: string
  size_bytes: number
  metadata: ModelMetadata
}

export interface ModelPricing {
  prompt: string
  completion: string
}

export interface ModelLimits {
  context?: number
}

export interface ModelMeta {
  n_ctx_train?: number
  n_ctx?: number
  n_params?: number
  /** Server software the listing entry identified ("llamacpp"); sent back unchanged when the model is added. */
  serving?: string
}

export interface ProviderModelInfo {
  id: string
  /** The catalogue's own label, sent only when it differs from the id. Shown and searched, never saved. */
  display_name?: string
  pricing?: ModelPricing
  limits?: ModelLimits
  meta?: ModelMeta
}

// TuningSettings is the concrete agent-tuning + safety-timeout set produced by
// getDefaultModelSettings() (provider defaults, all fields required). It is the
// tuning slice of ModelForm minus the local-serving/identity fields.
export interface TuningSettings {
  max_steps: number
  context_budget: number
  max_tokens: number
  temperature: number
  reasoning_budget: number
  reasoning_enabled: boolean
  timeout_minutes: number
  tool_call_format: string
  prefill: boolean
  tool_timeout_seconds: number
  filesystem_tool_timeout_seconds: number
  max_plan_duration_minutes: number
  max_plan_steps: number
  guardrail_timeout_seconds: number
  guardrail_timeout_behavior: string
  guardrail_approval_timeout_seconds: number
  loop_strategy: LoopStrategy
}

// ModelForm is the editable shape for the model add/edit form (ModelFormFields).
// Mirrors the model create/update payload (see Model/ModelForm) plus local-serving fields;
// kept as a discrete form type
// rather than reused request types so UI-only fields (key, port, args) stay
// explicit. Extends TuningSettings so the tuning/safety fields are defined once
// and stay in lockstep with getDefaultModelSettings().
export interface ModelForm extends TuningSettings {
  key: string
  id: string
  name: string
  filename: string
  port: number
  args: string[]
  default_args: boolean
  slot_timeout: number
}

// ModelBanner is the persistent model-config warning surfaced via the app
// banner. severity uses the shared BannerSeverity union (model banners only
// ever emit 'critical' | 'notice').
export interface ModelBanner {
  severity: BannerSeverity
  message: string
  // HTML variant of the message (app-controlled, never user input).
  html?: string
  // Action button that deep-links to a Settings section.
  action?: BannerAction
}

// ProviderManifest describes a provider as discovered/registered by the backend
// for provider-model selection UI.
export interface ProviderManifest {
  id: string
  name: string
  default_base_url: string
  archetype: string
  icon?: string
}


// TuningFieldPolicy is the field-policy result for the model tuning form,
// driven by the server-computed workload_class (single authority).
/** What the model editor opens on: a configured model, a new model of a provider (optionally with its key chosen), or a file found on disk. */
export type ModelEditorOpen =
  | { kind: 'edit'; model: Model }
  | { kind: 'add'; provider: ProviderType; key?: string }
  | { kind: 'file'; file: AvailableModel }

/** How the Models tab lists the models; a phone always shows cards. */
export const MODEL_VIEWS = ['cards', 'list'] as const
export type ModelView = (typeof MODEL_VIEWS)[number]

/** Which models the Models tab shows. */
export const MODEL_SCOPES = ['all', 'local', 'cloud'] as const
export type ModelScope = (typeof MODEL_SCOPES)[number]

export interface TuningFieldPolicy {
  workload: WorkloadClass
  isLocal: boolean
  isCloud: boolean
  isUnresolved: boolean
}

/** One entry of the Models page's provider rail: everything at once, this computer, or one cloud provider. */
export type RailId = 'all' | ProviderType
export interface ProviderRailEntry {
  id: RailId
  label: string
  /** What it holds, in a few words ("1 key · 2 models", "Not set up"). */
  summary: string
  /** success: a local model runs; info: a cloud provider with a key; error: its last key test failed; neutral: nothing running or set up. */
  state: StatusState
}

/** The models served by one API key; an empty key name is the group of models whose key is gone or was never named. */
export interface KeyModels {
  key: string
  models: Model[]
}
