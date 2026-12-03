import { API_ENDPOINTS } from '../../constants/api'
import type { PanelDef, PanelPressAnswer, PanelsAnswer, PanelView } from '../../types/panels'
import { del, get, post, put } from '../httpClient'

// Saving, removing and previewing a panel need the passphrase again (a saved panel calls its tools without asking); reading its data does not.
export const PanelsService = {
  list: (): Promise<PanelsAnswer> => get<PanelsAnswer>(API_ENDPOINTS.panels),
  /** A panel's data; fresh asks for a new read (the server allows one at most every 30 s). */
  data: (id: string, fresh = false): Promise<PanelView> => get<PanelView>(`${API_ENDPOINTS.panelData}?id=${encodeURIComponent(id)}${fresh ? '&fresh=1' : ''}`),
  add: (panel: PanelDef): Promise<PanelDef> => post<PanelDef>(API_ENDPOINTS.panels, panel),
  change: (panel: PanelDef): Promise<PanelDef> => put<PanelDef>(API_ENDPOINTS.panels, panel),
  remove: (id: string): Promise<void> => del<void>(`${API_ENDPOINTS.panels}?id=${encodeURIComponent(id)}`),
  preview: (panel: PanelDef): Promise<PanelView> => post<PanelView>(API_ENDPOINTS.panelPreview, panel),
  /** Presses one button of a saved panel; it asks for the passphrase, and the server runs the button's saved call once. */
  press: (id: string, action: number, values?: Record<string, string | number>): Promise<PanelPressAnswer> =>
    post<PanelPressAnswer>(API_ENDPOINTS.panelAction, values ? { id, action, values } : { id, action }),
}
