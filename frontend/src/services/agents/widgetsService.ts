import { API_ENDPOINTS } from '../../constants/api'
import type { PanelDef } from '../../types/panels'
import type { WidgetCode } from '../../types/widgets'
import { get, post } from '../httpClient'

// Code by its id. An id names its content, so a code once read never changes; the few a page shows are kept while it is open.
const read = new Map<string, Promise<WidgetCode>>()

// Widgets (ADR-0159). The code is written by the server's builder and only ever read here: a save names the build.
export const WidgetsService = {
  code(id: string): Promise<WidgetCode> {
    let answer = read.get(id)
    if (!answer) {
      answer = get<WidgetCode>(`${API_ENDPOINTS.widgets}?id=${encodeURIComponent(id)}`)
      read.set(id, answer)
      answer.catch(() => read.delete(id))
    }
    return answer
  },
  /** Saves a ready build as a new widget panel, or in place of a saved widget (its id, so its card, stays). */
  save: (input: { build: string; title: string; replaces?: string }): Promise<PanelDef> => post<PanelDef>(API_ENDPOINTS.widgets, input),
}
