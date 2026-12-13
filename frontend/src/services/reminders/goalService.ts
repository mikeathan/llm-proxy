import type { GoalAction, GoalDraft, GoalItem, GoalList } from '../../types/goals'
import { apiFetch } from '../httpClient'
import { failureReason } from '../failureReason'

const UNAVAILABLE = 503
const JSON_HEADERS = { 'Content-Type': 'application/json' }
const path = (id: string) => `/admin/api/goals/${encodeURIComponent(id)}`

/** The owner's standing goals: listed, made, steered and moved between states here; the assistant only ever proposes one, in a chat. */
export class GoalService {
  /** A 503 means the goals service is off (the Reminders stack is not running): the list is empty and not `available`. */
  static async list(): Promise<GoalList> {
    const res = await apiFetch('/admin/api/goals')
    if (res.status === UNAVAILABLE) return { items: [], available: false }
    if (!res.ok) throw await failureReason(res, 'list goals')
    const body = (await res.json()) as { items: GoalItem[] }
    return { items: body.items, available: true }
  }

  static async get(id: string): Promise<GoalItem> {
    const res = await apiFetch(path(id))
    if (!res.ok) throw await failureReason(res, 'read goal')
    return res.json()
  }

  static async create(draft: GoalDraft): Promise<GoalItem> {
    const res = await apiFetch('/admin/api/goals', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(draft) })
    if (!res.ok) throw await failureReason(res, 'start goal')
    return res.json()
  }

  static async act(id: string, action: GoalAction): Promise<GoalItem> {
    const res = await apiFetch(`${path(id)}/${action}`, { method: 'POST' })
    if (!res.ok) throw await failureReason(res, `${action} goal`)
    return res.json()
  }

  static async steer(id: string, text: string): Promise<GoalItem> {
    const res = await apiFetch(`${path(id)}/steer`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ text }) })
    if (!res.ok) throw await failureReason(res, 'send to goal')
    return res.json()
  }
}
