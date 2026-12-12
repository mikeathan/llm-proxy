import type { LoopStrategy } from './model'
import type { NetworkGrant } from './admin'
import type { ScanDepth, ScanSettings, ScanWindow } from './netaudit'

// MemoryMode overrides the global hot-memory default for one surface ('' = use the default).
// Mirrors the backend models.MemoryMode.
export type MemoryMode = '' | 'on' | 'off'

// NotifyConfig delivers an automation's report through a communication
// connector (backend models.NotifyConfig). dedup_days 0 = the backend default.
export interface NotifyConfig {
  connector: string
  dedup?: boolean
  dedup_days?: number
  send_empty?: boolean
}

// TriggerType is the automation trigger kind: a clock (cron / interval), a person (manual) or an event
// (after another automation, when a file arrives, when a page changes).
export type TriggerType = 'cron' | 'interval' | 'manual' | 'after' | 'file' | 'watch'

// TaskMode is where an automation's task comes from: a file already in the workspace, or text written in the
// form (optionally started from a playbook) and saved as a new file.
export type TaskMode = 'existing' | 'new'

// AutomationPayload is what the create / update endpoints accept
// (POST …/workspaces/{ws}/automations, PUT …/automations/{name}).
export interface AutomationPayload {
  name: string
  trigger: { type: TriggerType; value: string; every?: string }
  task_file: string
  strategy: string
  model: string
  loop_strategy: LoopStrategy
  network_grant: NetworkGrant
  memory_mode: MemoryMode
  // null clears delivery on update.
  notify: NotifyConfig | null
  skip_if_busy: boolean
  journal: boolean
  // Prompt profile id; '' runs the default for automations.
  profile: string
  // A network audit's settings; only sent for an audit.
  scan?: ScanSettings
  // The tools an unattended run may use; absent means every tool. A draft from the assistant sets it to the tools it named.
  allowed_tools?: string[]
  // The recording a replay uses; set from the Recordings panel and only carried through an edit.
  recording_ref?: string
}

// AutomationFormData is the editable shape of the automation form. See
// composables/automation/useAutomationForm.ts.
export interface AutomationFormData {
  name: string
  triggerType: TriggerType
  triggerValue: string
  // How often a watch trigger looks ("30m"); empty for every other trigger.
  triggerEvery: string
  taskFile: string
  strategy: string
  model: string
  loopStrategy: LoopStrategy
  networkGrant: NetworkGrant
  memoryMode: MemoryMode
  // Delivery: notifyConnector '' = results are not sent anywhere.
  notifyConnector: string
  notifyDedup: boolean
  // Kept as typed text so an empty field (= default retention) stays distinct from 0.
  notifyDedupDays: string
  notifySendEmpty: boolean
  skipIfBusy: boolean
  journal: boolean
  // Prompt profile id; '' runs the default for automations.
  profile: string
  // The tools its runs may use, as stored (set by a draft from the assistant); empty means every tool. Not edited here: the
  // form keeps it so an update, which replaces the whole automation, does not drop it.
  allowedTools: string[]
  // A network audit's settings, as typed: networks as comma-separated text (empty = every allowed network).
  scanTargets: string
  scanDepth: ScanDepth
  scanPorts: string
  scanChecks: boolean
  scanKnownVulns: boolean
  scanWindow: ScanWindow
}

// Where an automation sits on the Automations page: what needs a look comes first, Quiet last.
export type AutomationGroupId = 'needs' | 'failing' | 'running' | 'quiet'
