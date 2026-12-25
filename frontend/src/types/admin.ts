// Global configuration types
import type { SavedKeysState } from './savedKeys'
import type { LoopStrategy, Model, AvailableModel, ActiveModel } from './model'

export type ProviderType = 'local' | 'gemini' | 'openai' | 'openrouter' | 'nvidia' | 'opencode-go'
// The sections of Settings. Everything about models (the models, providers and keys, the local engine, routing and the model
// processes) is on the Models page (Constitution III.8 as amended 2026-11-26).
export type SettingsTab = 'appearance' | 'memory' | 'storage' | 'limits' | 'guardrails' | 'security' | 'communication' | 'search' | 'agents' | 'sign-in' | 'stacks' | 'weather'

export interface APIKeyItem {
  id: string
  name: string
  key: string
  base_url?: string
}

// The add / edit connector form in Settings · Communication. Tokens are
// write-only: `token` holds a newly typed bot token, never the stored one.
export interface ConnectorForm {
  name: string
  type: string
  chat_id: string
  workspace_id: string
  // Hours a Telegram conversation stays open after its last message ("" = a fresh conversation per message).
  continuity_hours: string
  // The one Telegram user whose messages run; required when chat_id is a group (a negative ID).
  owner_user_id: string
  // "on" sends this connector's workspace's blocked tool calls to the chat with buttons to approve or deny; "" is off.
  remote_approvals: string
  token: string
  webhook_token: string
  // Email connector fields (the password is `token`).
  host: string
  port: string
  security: string
  username: string
  from: string
  to: string
}

// A mail provider the email connector help can fill in: only the connection (server, security, port), never the
// account, the password or the recipient.
export interface EmailProviderPreset {
  id: string
  name: string
  host: string
  security: 'tls' | 'starttls'
  port: string
  /** Where the app password comes from, in words (a menu path or a page). */
  passwordSteps: string
  /** The page that creates the app password, when it is a verified stable address. */
  passwordUrl?: string
  passwordUrlLabel?: string
  /** One thing that commonly goes wrong with this provider. */
  note: string
}

// The Settings tabs, in order. Each holds one or more Settings sections (routes).
export const SETTINGS_GROUP_IDS = ['general', 'safety', 'connectors', 'appearance'] as const
export type SettingsGroupId = (typeof SETTINGS_GROUP_IDS)[number]

// The panels of Settings · General (each belongs to one of its sections, constants/settings.ts).
export const GENERAL_PANELS = ['memory', 'reminders', 'attention', 'storage', 'logging'] as const
export type GeneralPanel = (typeof GENERAL_PANELS)[number]

// One Settings tab: its sections are the `/settings/<section>` routes it covers.
export interface SettingsTabGroup {
  id: SettingsGroupId
  label: string
  sections: SettingsTab[]
}

// The last "Test connection" of a provider's key in Settings.
export interface ProviderTestStatus {
  loading: boolean
  error?: string
  success?: string
}

// What "Test connection" sends for the selected key.
export interface ProviderKeyTest {
  key: string
  name: string
  id: string
  base_url?: string
}

export interface TerminalGuardrailsConfig {
  enabled: boolean
  allowed_commands: string[]
  allowed_env_vars?: string[]
  blocked_patterns?: string[]
  path_extensions?: string[]
  timeout_seconds: number
  session_idle_timeout_seconds: number
  max_output_size_chars: number
}

export interface FileSystemGuardrailsConfig {
  enabled: boolean
  read_only: boolean
  max_file_size_kb: number
  allowed_extensions?: string[]
  blocked_filenames?: string[]
}

export interface SearchGuardrailsConfig {
  enabled: boolean
  max_query_len: number
  blocked_sites: string[]
}

export interface CommunicationGuardrailsConfig {
  enabled: boolean
  require_review: boolean
  max_messages_per_task: number
}

export interface NetworkGuardrailsConfig {
  enabled: boolean
  allow_lan_access: boolean
  allow_internet_access: boolean
  blocked_domains?: string[]
  blocked_ips?: string[]
  max_fetch_size_kb: number
  timeout_seconds: number
}

export interface GlobalGuardrailsConfig {
  block_secrets: boolean
  user_blocked_patterns: string[]
}

export interface AgentGuardrailsConfig {
  global: GlobalGuardrailsConfig
  terminal: TerminalGuardrailsConfig
  search: SearchGuardrailsConfig
  communication: CommunicationGuardrailsConfig
  filesystem: FileSystemGuardrailsConfig
  network: NetworkGuardrailsConfig
}

// A section of a guardrail policy (the keys of AgentGuardrailsConfig).
export type GuardrailSection = keyof AgentGuardrailsConfig

// Where a workspace's effective guardrail value comes from, given how the
// backend merges a workspace layer over the global policy (MergeWith):
// unchanged from the global policy, tightened / replaced by the workspace, or
// loosened by it (an exception to the global policy).
export type GuardrailSource = 'inherited' | 'overridden' | 'exception'

// One field of the guardrail form: which control edits it, and its copy.
export interface GuardrailFieldSpec {
  field: string
  label: string
  control: 'toggle' | 'list' | 'number'
  hint?: string
  placeholder?: string
}

// One section of the guardrail form. `switchField` is the switch that turns the
// tool on (its fields show only while it is on).
export interface GuardrailSectionSpec {
  section: GuardrailSection
  title: string
  switchField?: string
  fields: GuardrailFieldSpec[]
}

// How the backend merges one guardrail field of a workspace layer (MergeWith):
// on-wins / off-wins — the layer can only switch it on / off; union — lists
// are joined; positive — a number above 0 replaces; layer — always the
// layer's value; present — the layer's value whenever the layer has the
// section. `loosens` marks fields where the workspace value widens what the
// agent may do (an exception) rather than tightening it.
export interface GuardrailMergeRule {
  kind: 'on-wins' | 'off-wins' | 'union' | 'positive' | 'layer' | 'present'
  loosens: boolean
}

export interface ProviderItem {
  type: ProviderType
  base_url?: string
  project_id?: string
  region?: string
  llama_server_binary?: string
  model_dir?: string
  default_args?: string[]
  environment?: Record<string, string>
  api_keys?: APIKeyItem[]
}

// Global configuration types
export interface ConnectorConfig {
  type: string
  enabled: boolean
  settings: Record<string, string>
  secret_ref?: string
  webhook_url?: string
}

export interface CommunicationConfig {
  connectors: Record<string, ConnectorConfig>
}

// Internet-search backend selection (backend models.SearchProvider enum). The
// live option list is surfaced by the backend as config.search_providers — this
// union covers the known values and helpers degrade gracefully for unknowns.
export type SearchProvider = 'tavily' | 'brave' | 'serpapi'

export interface SearchConfig {
  provider?: SearchProvider
  max_results?: number
}

// The one place and forecast service the whole app reads weather for (backend models.WeatherConfig, ADR-0092). The service's key is a stored secret
// (category "weather"), never part of this block. Coordinates are stored rounded to 0.1 degree.
export interface WeatherPlace {
  name: string
  latitude: number
  longitude: number
}

// What the Weather card reads (backend weather.Reading): the next hours and days from the service's cache, or the state and its words when there is none.
export type WeatherState = 'ok' | 'not_set_up' | 'no_key' | 'key_refused' | 'unavailable'

export interface WeatherReadingHour {
  time: string
  condition: string
  temperature?: number
  rain_chance?: number
  feels_like?: number
  wind_kmh?: number
  /** The service says this hour is dark: the card draws the moon. Absent means day. */
  night?: boolean
}

export interface WeatherReadingDay {
  date: string
  condition: string
  high?: number
  low?: number
  rain_chance?: number
  sunrise?: string
  sunset?: string
}

export interface WeatherReading {
  state: WeatherState
  problem?: string
  place?: string
  hours?: WeatherReadingHour[]
  days?: WeatherReadingDay[]
  stale?: boolean
  age_minutes?: number
  attribution?: string
}

export interface WeatherConfig {
  provider?: string
  place?: WeatherPlace
}

// One forecast service as the backend describes it (config.weather_providers), so the screen hardcodes no list, region or key rule.
export interface WeatherProviderInfo {
  id: string
  label: string
  region?: string
  requires_key: boolean
  key_help?: string
}

export interface WeatherTestHour {
  time: string
  condition: string
  temperature?: number
  precipitation_probability?: number
  wind?: number
}

export interface WeatherTestDay {
  date: string
  condition: string
  high?: number
  low?: number
  precipitation_probability?: number
}

// What POST /admin/api/weather/test answers: the forecast the app would show, or why it cannot (state names the kind of problem).
export type WeatherTestResult =
  | { ok: true; place: string; timezone: string; hours: WeatherTestHour[]; days: WeatherTestDay[]; attribution: string; stale: boolean; problem?: string }
  | { ok: false; state: 'not_set_up' | 'no_key' | 'key_refused' | 'unavailable'; problem: string }

export interface WebhookInfo {
  url: string
  pending_updates: number
  last_error?: string
  last_error_date?: number
  error_code?: string
  allowed_updates?: string[]
}

// What registering a webhook answers: warning (a fragile address) and menu_warning (the command menu could not be set) are optional.
export interface WebhookCreated {
  status: string
  url: string
  warning?: string
  menu_warning?: string
}

export type VerifyState = 'idle' | 'checking' | 'registered' | 'unregistered' | 'error'

export interface WebhookUIState {
  host: string
  info: WebhookInfo | null
  creating: boolean
  verifying: boolean
  deleting: boolean
  verifyState: VerifyState
  verifyMsg: string
  statusMsg: string
  // A problem with the address, shown in plain words: the code (see constants/webhookProblems.ts) and the raw text.
  problemCode: string
  problemDetail: string
  warning: string
}

// ReasoningCapability describes whether (and how) a provider's reasoning toggle
// can be rendered. Surfaced by the backend per provider via provider_defaults;
// the UI never hardcodes provider names.
export interface ReasoningCapability {
  supported: boolean
  toggleable: boolean
  default_enabled: boolean
  mode: string
}

export interface AgentDefaults {
  max_steps: number
  context_budget: number
  max_tokens: number
  temperature: number
  reasoning_budget: number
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
  reasoning?: ReasoningCapability
  // supports_base_url is surfaced by the backend per provider (provider_defaults);
  // it replaces the previously hardcoded OpenAI-compatible provider list.
  supports_base_url?: boolean
}

export interface GlobalConfig {
  providers: Record<string, ProviderItem>
  agents?: AgentDefinition[]
  workspaces_dir?: string
  model_host: string
  idle_timeout_seconds: number
  gpu_provider?: string
  gpu_binary?: string
  gpu_index?: number
  gpu_sysfs_path?: string
  gpu_sample_interval_seconds?: number
  gpu_smoothing_alpha?: number
  primary_model?: string
  fallback_model?: string
  default_args?: string[]
  guardrails: AgentGuardrailsConfig
  communication: CommunicationConfig
  search?: SearchConfig
  // Backend-driven search-provider option list (mirrors loop_strategy_options).
  // The Settings dropdown is driven by this; constants/search.ts is a fallback.
  search_providers?: string[]
  weather?: WeatherConfig
  weather_providers?: WeatherProviderInfo[]
  agent_defaults: AgentDefaults
  provider_defaults?: Record<string, AgentDefaults>
  loop_strategy_options?: string[]
  run_logging?: { enabled: boolean }
  // Agent-loop behaviour for every run; an absent field means its default (adaptive result cap on).
  agent?: AgentConfig
  // Run scheduler admission limits (global-run-lane plan).
  scheduler?: SchedulerConfig
  // Global hot-memory defaults; an automation or a workspace's assistant may override them.
  memory?: MemoryHotDefaults
  // Where reminders go and which timezone chat-app reminders use.
  reminders?: RemindersConfig
  // When the assistant may message you on its own (quiet hours, a daily limit, a digest). Absent = off.
  attention?: AttentionConfig
}

export interface AttentionConfig {
  enabled?: boolean
  // "HH:MM" on the owner's clock (the Reminders timezone); empty = the default.
  quiet_start?: string
  quiet_end?: string
  // Messages a day before the rest wait for the digest; 0 or absent = the default.
  budget?: number
  digest_at?: string
  // Urgent messages that may pass one night's quiet hours; 0 or absent = the default.
  urgent_cap?: number
  // Minutes a connector the owner wrote from counts as present: a message for every connector goes to it alone. 0 or absent = off.
  presence_minutes?: number
}

export interface RemindersConfig {
  // Connector types (telegram, slack, …) ticked off for reminders; every other enabled connector gets them.
  skip_connectors?: string[]
  // IANA timezone name; empty = the server's.
  timezone?: string
}

export interface MemoryHotDefaults {
  assistant_hot: boolean
  automation_hot: boolean
}

/** Agent-loop settings that apply to every run, chat and automation alike. */
export interface AgentConfig {
  /** Size one tool result from the room left in the model's window (never below 3000 characters); off keeps a fixed 3000. */
  adaptive_result_cap?: boolean
  /** The cloud model helpers (delegated sub-agents) run on; empty turns delegation off. */
  subagent_model?: string
  /** How many helpers may run at once across the app; 0 or absent means the default (3). */
  subagent_concurrency?: number
}

export interface SchedulerConfig {
  local_concurrency: number
  cloud_concurrency: number
  preempt_automations: boolean
  // Inbound admission for external /v1 callers asking for a local model.
  // Wait budget in seconds: the cap on a caller-requested X-Queue-Wait, and
  // the park duration when inbound_wait_by_default is on. 0 refuses
  // immediately, -1 waits indefinitely.
  inbound_wait_seconds?: number
  // Park a caller that sends no X-Queue-Wait header (for up to
  // inbound_wait_seconds) instead of refusing it. Off by default.
  inbound_wait_by_default?: boolean
  // How many callers may wait at once (always enforced).
  inbound_max_queued?: number
  // Whether a contended caller may cancel the run holding the model. Off by
  // default: otherwise only the operator's "Serve now" evicts.
  inbound_preempt?: boolean
}

export interface AgentDefinition {
  id: string
  name: string
  provider_id: string
  model_id: string
  system_prompt: string
  tools: string[]
}

export interface ProcessInfo {
  pid: number
  binary: string
  model?: string
  port?: number
  started: string
  uptime: string
  active: boolean
}

export interface ProcessListResponse {
  processes: ProcessInfo[]
}

export interface ProcessKillResponse {
  status: string
  pid: number
}

export interface AdminState {
	models: Model[]
	available: AvailableModel[]
	next_port: number
	active?: ActiveModel
	config: GlobalConfig
	// Why the last local model start failed (the server's own error line), empty once a launch is under way again.
	model_error?: string
	// Whether the saved keys can be read (absent from an older server).
	secrets_state?: SavedKeysState
}

// Host sandboxing (backend models.HostSandboxingConfig, host-settings GET/PUT).
// filesystem/network are optional booleans: absent (undefined) = undecided —
// filesystem undecided means ON (jail active), network undecided means ALLOWED
// (legacy) and drives the migration banner. egress_proxy is 0 (off) or a port.
export interface SandboxingConfig {
  enabled: boolean
  functional: boolean
  max_memory_mb: number
  max_storage_gb: number
  filesystem?: boolean
  network?: boolean
  /** True lets the programs agents run make Unix sockets; absent or false refuses them (the file jail does not control them). */
  unix_sockets?: boolean
  /** The privileged-helper actions the operator has turned on (catalogue IDs); absent or empty is off. Saved only with the passphrase. */
  helper_actions?: string[]
  egress_proxy: number
  /** True holds agents' shells to the egress proxy: they can connect nowhere else. Absent or false leaves them free to go round it. */
  egress_only?: boolean
  egress_allow_domains?: string[]
  egress_deny_domains?: string[]
}

export interface HostSettings {
  sandboxing: SandboxingConfig
  // Runtime projection of what this host ACTUALLY enforces (backend
  // models.SandboxEffective, SPEC-006 §II.7.4). Optional — older backends (or
  // the moment before the provider is wired) omit it. Never persisted; a PUT
  // must not send it back.
  effective?: SandboxEffective
}

// Backend models.SandboxEffective — mechanism per surface plus the reason when
// the requested enforcement is not available on this host ("downgrade never
// silent"). Mechanism values: 'none' | 'landlock' | 'seatbelt' | 'bwrap' (or a
// future OS mechanism).
export interface SandboxEffective {
  filesystem: SandboxSurface
  network: SandboxSurface
  /** Whether children are refused Unix sockets; older servers omit it. */
  unix_sockets?: SandboxSurface
  /** Whether children are refused signals to processes outside their own jail; older servers omit it. */
  signals?: SandboxSurface
  /** Whether children are refused reading what other programs were started with, keys included; older servers omit it. */
  environments?: SandboxSurface
  /** Where a shell with its network on is refused to connect; older servers omit it. */
  shell_ports?: SandboxSurface
  provider: string
}

export interface SandboxSurface {
  mechanism: string
  reason?: string
}

// Terminal session view (backend models.TerminalSessionView, GET
// /admin/api/terminals/sessions). A workspace can hold up to two pooled
// sessions (network on/off, plan D8) — network_on disambiguates the pool key.
export interface TerminalSessionView {
  workspace_id: string
  last_used: string
  host_path: string
  network_on: boolean
}

// Per-automation network grant (backend models.NetworkScope): '' = inherit the
// workspace scope; 'none' | 'lan' | 'internet_only' | 'internet' override it for
// that run. 'lan' = local network only; 'internet_only' = internet with the
// local network blocked; 'internet' = local network + internet.
export type NetworkGrant = '' | 'none' | 'lan' | 'internet_only' | 'internet'

// Host network master-switch state as read for run-grant warnings: 'on'/'off'
// once the host settings respond, 'unknown' before/if they do not.
export type HostNetworkState = 'on' | 'off' | 'unknown'

/** How `waitForRestart` ended after Restart backend. */
export type RestartWait = 'back' | 'timeout'

export interface RestartWaitOptions {
  /** True while the backend answers (healthy, or up but asking to sign in). */
  probe: () => Promise<boolean>
  sleep: (ms: number) => Promise<void>
  now: () => number
  intervalMs: number
  /** How long to wait to see the old process go before an answer counts anyway. */
  downWaitMs: number
  /** How long to wait in all before giving up. */
  timeoutMs: number
}
