import type { Automation, AutomationJournal, SavedReports, AutomationRun, AgentState, DispatcherMetrics, TriggerResponse, RecordingMeta, RecordingStatus } from '../../types/dispatcher'
import type { WorkspaceTree } from '../../types/workspace'
import type { HeartbeatConfig, HeartbeatState } from '../../types/heartbeat'
import type { AutomationPayload } from '../../types/automation'
import type { TriggerValue } from '../../types/schedule'
import type { SchedulePreview } from '../../types/schedule'
import { get, post, put, del } from '../httpClient'
import { encodeFilePath } from '../../utils/workspace/filePath'

const BASE_URL = '/admin/api/dispatcher'
const RECORDINGS_URL = '/admin/api/recordings'

export const DispatcherService = {
  async listAutomations(): Promise<Automation[]> {
    return get<Automation[]>(`${BASE_URL}/automations?summary=1`)
  },

  /** `scanTarget` points a network audit at one device for this run only. */
  async triggerAutomation(workspace: string, automation: string, recordingRef?: string, scanTarget?: string): Promise<TriggerResponse> {
    const params = new URLSearchParams()
    if (recordingRef) params.set('recording_ref', recordingRef)
    if (scanTarget) params.set('scan_target', scanTarget)
    const query = params.toString()
    return post<TriggerResponse>(`${BASE_URL}/trigger/${workspace}/${automation}${query ? `?${query}` : ''}`)
  },

  async getAutomationJournal(workspace: string, automation: string): Promise<AutomationJournal> {
    return get<AutomationJournal>(`${BASE_URL}/workspaces/${workspace}/automations/${automation}/journal`)
  },

  async getAutomationReports(workspace: string, automation: string): Promise<SavedReports> {
    return get<SavedReports>(`${BASE_URL}/workspaces/${workspace}/automations/${automation}/reports`)
  },

  async clearAutomationJournal(workspace: string, automation: string): Promise<void> {
    return del<void>(`${BASE_URL}/workspaces/${workspace}/automations/${automation}/journal`)
  },

  async getMetrics(): Promise<DispatcherMetrics> {
    return get<DispatcherMetrics>(`${BASE_URL}/metrics`)
  },

  async listWorkspaces(): Promise<{id: string}[]> {
    return get<{id: string}[]>(`${BASE_URL}/workspaces`)
  },

  async createWorkspace(id: string): Promise<void> {
    return post<void>(`${BASE_URL}/workspaces`, { id })
  },

  // Bounded recursive listing: files and directories, workspace-relative paths.
  async listWorkspaceTree(workspace: string): Promise<WorkspaceTree> {
    return get<WorkspaceTree>(`${BASE_URL}/workspaces/${workspace}/tree`)
  },

  // File paths may be nested; encodeFilePath keeps the separators.
  async readWorkspaceFile(workspace: string, file: string): Promise<string> {
    const data = await get<{ content: string }>(`${BASE_URL}/workspaces/${workspace}/files/${encodeFilePath(file)}`)
    return data.content
  },

  // The address of an image file's own bytes (the server serves only its listed image types this way), for an <img>.
  rawWorkspaceFileUrl(workspace: string, file: string): string {
    return `${BASE_URL}/workspaces/${workspace}/files/${encodeFilePath(file)}?raw=1`
  },

  async writeWorkspaceFile(workspace: string, file: string, content: string): Promise<void> {
    return put<void>(`${BASE_URL}/workspaces/${workspace}/files/${encodeFilePath(file)}`, { content })
  },

  // A file, or a folder with everything under it (?recursive=true).
  async deleteWorkspacePath(workspace: string, path: string): Promise<void> {
    return del<void>(`${BASE_URL}/workspaces/${workspace}/files/${encodeFilePath(path)}?recursive=true`)
  },

  async deleteWorkspace(workspace: string): Promise<void> {
    return del<void>(`${BASE_URL}/workspaces/${workspace}`)
  },

  async createAutomation(workspace: string, automation: AutomationPayload): Promise<void> {
    return post<void>(`${BASE_URL}/workspaces/${workspace}/automations`, automation)
  },

  async updateAutomation(workspace: string, oldName: string, automation: AutomationPayload): Promise<void> {
    return put<void>(`${BASE_URL}/workspaces/${workspace}/automations/${oldName}`, automation)
  },

  async deleteAutomation(workspace: string, automation: string): Promise<void> {
    return del<void>(`${BASE_URL}/workspaces/${workspace}/automations/${automation}`)
  },

  async stopAutomation(workspace: string): Promise<void> {
    return post<void>(`${BASE_URL}/stop/${workspace}`)
  },

  // Cancels a queued (not yet running) automation entry so it never starts.
  async cancelQueued(workspace: string, automation: string): Promise<void> {
    return del<void>(`${BASE_URL}/queue/${encodeURIComponent(workspace)}/${encodeURIComponent(automation)}`)
  },

  async getWorkspaceState(workspace: string): Promise<AgentState> {
    return get<AgentState>(`${BASE_URL}/workspaces/${workspace}/state?summary=1`)
  },

  /** The run list without each run's output and event log: what the pages re-read on a timer. */
  async getActivitySummary(): Promise<AutomationRun[]> {
    return get<AutomationRun[]>(`${BASE_URL}/activity?summary=1`)
  },

  /** One run, whole (output and events). With its workspace, everything that workspace keeps is searched, not only the recent runs. */
  async getActivityRun(id: string, workspace?: string): Promise<AutomationRun> {
    return get<AutomationRun>(`${BASE_URL}/activity/${encodeURIComponent(id)}${workspace ? `?workspace=${encodeURIComponent(workspace)}` : ''}`)
  },

  async getWorkspaceConfig(workspace: string): Promise<any> {
    return get<any>(`${BASE_URL}/workspaces/${workspace}/config`)
  },

  async updateWorkspaceConfig(workspace: string, config: any): Promise<void> {
    return put<void>(`${BASE_URL}/workspaces/${workspace}/config`, config)
  },

  /** Whether a trigger is valid and when it would next run, read by the scheduler's own parser. Nothing is saved. */
  async previewSchedule(trigger: TriggerValue, count?: number): Promise<SchedulePreview> {
    return post<SchedulePreview>(`${BASE_URL}/schedule/preview`, { trigger, count })
  },

  async getHeartbeat(workspace: string): Promise<HeartbeatState> {
    return get<HeartbeatState>(`${BASE_URL}/workspaces/${workspace}/heartbeat`)
  },

  // Saves the settings and returns the state they produce (lane, checks, last check).
  async putHeartbeat(workspace: string, config: HeartbeatConfig): Promise<HeartbeatState> {
    return put<HeartbeatState>(`${BASE_URL}/workspaces/${workspace}/heartbeat`, config)
  },

  async getAllWorkspaceConfigs(): Promise<Record<string, any>> {
    const workspaces = await this.listWorkspaces()
    const configs: Record<string, any> = {}
    await Promise.all(workspaces.map(async (ws) => {
      try {
        configs[ws.id] = await this.getWorkspaceConfig(ws.id)
      } catch {
        // Skip workspaces that fail to load config
      }
    }))
    return configs
  },

  // --- Recordings ---

  async getRecordingStatus(): Promise<RecordingStatus> {
    return get<RecordingStatus>(`${RECORDINGS_URL}/status`)
  },

  async listRecordings(automation?: string): Promise<RecordingMeta[]> {
    const qs = automation ? `?automation=${encodeURIComponent(automation)}` : ''
    return get<RecordingMeta[]>(`${RECORDINGS_URL}${qs}`)
  },

  async getRecording(id: string): Promise<RecordingMeta> {
    return get<RecordingMeta>(`${RECORDINGS_URL}/${encodeURIComponent(id)}`)
  },

  async deleteRecording(id: string): Promise<void> {
    return del<void>(`${RECORDINGS_URL}/${encodeURIComponent(id)}`)
  },

  // Delete a single automation run (and its on-disk run directory when one
  // exists) by history ID so individual runs can be pruned from the UI.
  async deleteRun(workspace: string, runID: string): Promise<void> {
    const base = `/admin/api/dispatcher/runs/${encodeURIComponent(workspace)}/run/${encodeURIComponent(runID)}`
    return del<void>(base)
  },

  // Delete every run directory for an automation across all model subdirs and
  // purge the matching history from state.json (the "clear all runs" action).
  async deleteAutomationRuns(workspace: string, automation: string): Promise<void> {
    const base = `/admin/api/dispatcher/runs/${encodeURIComponent(workspace)}/${encodeURIComponent(automation)}`
    return del<void>(base)
  },

  async setAutomationRecordingRef(workspace: string, automation: string, recordingRef: string): Promise<void> {
    const config = await this.getWorkspaceConfig(workspace)
    const auto = config.automations?.find((a: any) => a.name === automation)
    if (!auto) throw new Error('Automation not found in config')
    auto.recording_ref = recordingRef
    await this.updateWorkspaceConfig(workspace, config)
  },

  async clearAutomationRecordingRef(workspace: string, automation: string): Promise<void> {
    const config = await this.getWorkspaceConfig(workspace)
    const auto = config.automations?.find((a: any) => a.name === automation)
    if (!auto) throw new Error('Automation not found in config')
    delete auto.recording_ref
    await this.updateWorkspaceConfig(workspace, config)
  }
}
