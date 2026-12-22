import { API_ENDPOINTS } from '../../constants/api'
import type { PanelDef, PanelPiece } from '../../types/panels'
import type { WidgetCode, WidgetFault } from '../../types/widgets'
import { get, post } from '../httpClient'

interface WidgetSave { build: string; title: string; replaces?: string }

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
  /** Starts a new build from a finished one that is not saved: the owner's words, or the place it failed at. The code is the server's own. */
  change: (input: { build: string; readings?: PanelPiece[] } & ({ change: string } | { error: WidgetFault })): Promise<{ build: string }> => post(API_ENDPOINTS.widgetChange, input),
  /** Saves a ready build as a new widget panel, or in place of a saved widget (its id, so its card, stays). */
  save: (input: WidgetSave): Promise<PanelDef> => post<PanelDef>(API_ENDPOINTS.widgets, input),
  /** The same with the readings the widget is given, or over a widget that has some: it asks for the passphrase. */
  saveWithReadings: (input: WidgetSave & { readings: PanelPiece[]; every?: number }): Promise<PanelDef> => post<PanelDef>(API_ENDPOINTS.widgetReadings, input),
  /** Confirms with the passphrase that this code may have its readings in a browser that cannot keep its frame closed; the server keeps nothing. */
  allow: (panel: PanelDef): Promise<unknown> => post(API_ENDPOINTS.widgetAllow, { id: panel.id, widget: panel.widget }),
}
