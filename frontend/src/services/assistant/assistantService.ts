import type {
  ChatRequestPayload,
  ChatResponsePayload,
  CancelAgentResponse,
  SessionBrief,
  AssistantSession,
  ActiveRunsResponse,
  GlobalActiveRunsResponse,
} from '../../types/assistant'
import type { MemorySuggestion } from '../../types/memory'
import type { AutomationDraftResponse } from '../../types/setup'
import { API_ENDPOINTS } from '../../constants/api'
import { apiFetch } from '../httpClient'

export class AssistantService {
  static async sendMessage(payload: ChatRequestPayload, signal?: AbortSignal): Promise<ChatResponsePayload> {
    const res = await apiFetch('/admin/api/conversation/message', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      signal,
      body: JSON.stringify({
        workspace_id: payload.workspace_id,
        conversation_id: payload.conversation_id || '',
        message: payload.message,
        timezone: payload.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone,
        ...(payload.model ? { model: payload.model } : {}),
        ...(payload.profile ? { profile: payload.profile } : {}),
        ...(payload.agent ? { agent: payload.agent } : {}),
        ...(payload.use_helpers ? { use_helpers: true } : {}),
        ...(payload.use_scene ? { use_scene: true } : {}),
        ...(payload.tool_hint ? { tool_hint: payload.tool_hint } : {}),
        ...(payload.job ? { job: payload.job } : {}),
      }),
    })

    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Chat failed: ${res.status} - ${text}`)
    }

    return res.json()
  }

  static async listSessions(workspaceId: string): Promise<SessionBrief[]> {
    const res = await apiFetch(`/admin/api/conversation/sessions/${workspaceId}`)
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Failed to list sessions: ${res.status} - ${text}`)
    }
    return res.json()
  }

  static async getSession(workspaceId: string, sessionId: string): Promise<AssistantSession> {
    const res = await apiFetch(`/admin/api/conversation/sessions/${workspaceId}/${sessionId}`)
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Failed to load session: ${res.status} - ${text}`)
    }
    return res.json()
  }

  // Asks the chat's model which facts in the conversation are worth remembering. Saves nothing. A failure carries the
  // backend's own sentence ("The model is busy right now…"), not a status line.
  static async reviewMemories(workspaceId: string, sessionId: string): Promise<MemorySuggestion[]> {
    const res = await apiFetch(`/admin/api/conversation/sessions/${workspaceId}/${sessionId}/memory-review`, { method: 'POST' })
    if (!res.ok) {
      const body = await res.json().catch(() => null) as { error?: string } | null
      throw new Error(body?.error || `The review failed (${res.status}).`)
    }
    const data = await res.json() as { suggestions?: MemorySuggestion[] }
    return data.suggestions ?? []
  }

  // Drafts an automation from a finished chat (its tool work, least-privilege defaults, one model call for the task text).
  // Writes nothing. A failure carries the backend's own sentence.
  static async draftAutomation(workspaceId: string, sessionId: string): Promise<AutomationDraftResponse> {
    const res = await apiFetch(`/admin/api/conversation/sessions/${workspaceId}/${sessionId}/automation-draft`, { method: 'POST' })
    if (!res.ok) {
      const body = await res.json().catch(() => null) as { error?: string } | null
      throw new Error(body?.error || `The draft failed (${res.status}).`)
    }
    return res.json()
  }

  // What a finished chat gives a new goal: the owner's first words and the workspace. No model is called and nothing is written.
  static async draftGoal(workspaceId: string, sessionId: string): Promise<{ workspace: string; outcome: string }> {
    const res = await apiFetch(`/admin/api/conversation/sessions/${workspaceId}/${sessionId}/goal-draft`, { method: 'POST' })
    if (!res.ok) {
      const body = await res.json().catch(() => null) as { error?: string } | null
      throw new Error(body?.error || `The goal could not be started (${res.status}).`)
    }
    return res.json()
  }

  static async deleteSession(workspaceId: string, sessionId: string): Promise<void> {
    const res = await apiFetch(`/admin/api/conversation/sessions/${workspaceId}/${sessionId}`, {
      method: 'DELETE',
    })
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Failed to delete session: ${res.status} - ${text}`)
    }
  }

  static async deleteAllSessions(workspaceId: string): Promise<void> {
    const res = await apiFetch(`/admin/api/conversation/sessions/${workspaceId}`, {
      method: 'DELETE',
    })
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Failed to delete all sessions: ${res.status} - ${text}`)
    }
  }

  static async renameSession(workspaceId: string, sessionId: string, title: string): Promise<AssistantSession> {
    const res = await apiFetch(`/admin/api/conversation/sessions/${workspaceId}/${sessionId}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ title }),
    })
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Failed to rename session: ${res.status} - ${text}`)
    }
    return res.json()
  }

  static async cancelAgent(
    workspaceId: string,
    sessionId: string
  ): Promise<CancelAgentResponse> {
    const res = await apiFetch('/admin/api/conversation/cancel', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        workspace_id: workspaceId,
        conversation_id: sessionId,
      }),
    })
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Failed to cancel agent: ${res.status} - ${text}`)
    }
    const data: CancelAgentResponse = await res.json()
    return data
  }

  static async getActiveRuns(workspaceId: string): Promise<ActiveRunsResponse> {
    const res = await apiFetch(API_ENDPOINTS.activeRuns(workspaceId))
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Failed to load active runs: ${res.status} - ${text}`)
    }
    return res.json()
  }

  static async getGlobalActiveRuns(): Promise<GlobalActiveRunsResponse> {
    const res = await apiFetch(API_ENDPOINTS.activeRunsGlobal)
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Failed to load running activity: ${res.status} - ${text}`)
    }
    return res.json()
  }

  // promoteQueuedRun serves a waiting external caller now, cancelling the run
  // that holds the model it needs. cancelQueuedRun drops it unserved. Both act
  // on a key from /admin/api/active-runs.
  static async promoteQueuedRun(key: string): Promise<void> {
    await this.queueAction(API_ENDPOINTS.queuePromote(key), 'promote', key)
  }

  static async cancelQueuedRun(key: string): Promise<void> {
    await this.queueAction(API_ENDPOINTS.queueCancel(key), 'cancel', key)
  }

  private static async queueAction(endpoint: string, action: string, key: string): Promise<void> {
    const res = await apiFetch(endpoint, { method: 'POST' })
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Failed to ${action} queued caller ${key}: ${res.status} - ${text}`)
    }
  }

  static async submitGuardrailDecision(decisionId: string, allow: boolean, persist: boolean): Promise<void> {
    const res = await apiFetch('/admin/api/conversation/guardrail-decision', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ decision_id: decisionId, allow, persist }),
    })
    if (!res.ok) {
      const text = await res.text()
      throw new Error(`Failed to submit guardrail decision: ${res.status} - ${text}`)
    }
  }
}
