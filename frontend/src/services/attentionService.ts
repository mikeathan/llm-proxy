import type { HeldList } from '../types/attention'
import { apiFetch } from './httpClient'
import { failureReason } from './failureReason'

/** The attention policy's held messages (ADR-0137): read only; the rules are saved with the other settings. */
export class AttentionService {
  static async held(): Promise<HeldList> {
    const res = await apiFetch('/admin/api/attention/held')
    if (!res.ok) throw await failureReason(res, 'read held messages')
    const list: HeldList = await res.json()
    return { ...list, items: list.items ?? [] }
  }
}
