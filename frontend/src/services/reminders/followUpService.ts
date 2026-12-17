import type { FollowUpItem, FollowUpList } from '../../types/followups'
import { apiFetch } from '../httpClient'
import { failureReason } from '../failureReason'

/** The assistant's follow-ups (ADR-0117): listed, snoozed and cancelled here, and a finished one deleted; only the assistant makes one, in a chat. */
export class FollowUpService {
  static async list(): Promise<FollowUpList> {
    const res = await apiFetch('/admin/api/followups')
    if (!res.ok) throw await failureReason(res, 'list follow-ups')
    return res.json()
  }

  static async cancel(id: string): Promise<void> {
    const res = await apiFetch(`/admin/api/followups/${encodeURIComponent(id)}/cancel`, { method: 'POST' })
    if (!res.ok) throw await failureReason(res, 'cancel follow-up')
  }

  /** Moves an open follow-up later by this many minutes (the server allows 1 to 1440). */
  static async snooze(id: string, minutes: number): Promise<FollowUpItem> {
    const res = await apiFetch(`/admin/api/followups/${encodeURIComponent(id)}/snooze`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ minutes }),
    })
    if (!res.ok) throw await failureReason(res, 'snooze follow-up')
    return res.json()
  }

  /** Deletes a finished follow-up; a waiting or running one is refused (409: cancel it first). */
  static async remove(id: string): Promise<void> {
    const res = await apiFetch(`/admin/api/followups/${encodeURIComponent(id)}`, { method: 'DELETE' })
    if (!res.ok) throw await failureReason(res, 'delete follow-up')
  }

  /** Deletes every finished follow-up and answers how many; the waiting and running ones stay. */
  static async clearFinished(): Promise<number> {
    const res = await apiFetch('/admin/api/followups/clear-finished', { method: 'POST' })
    if (!res.ok) throw await failureReason(res, 'clear finished follow-ups')
    return ((await res.json()) as { cleared: number }).cleared
  }
}
