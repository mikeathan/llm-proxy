import { API_ENDPOINTS } from '../../constants/api'
import type { PanelDef, PanelsAnswer, PanelView } from '../../types/panels'
import { del, get, post } from '../httpClient'

// Saving, removing and previewing a panel need the passphrase again (a saved panel calls its tools without asking); reading its data does not.
export const PanelsService = {
  list: (): Promise<PanelsAnswer> => get<PanelsAnswer>(API_ENDPOINTS.panels),
  data: (id: string): Promise<PanelView> => get<PanelView>(`${API_ENDPOINTS.panelData}?id=${encodeURIComponent(id)}`),
  add: (panel: PanelDef): Promise<PanelDef> => post<PanelDef>(API_ENDPOINTS.panels, panel),
  remove: (id: string): Promise<void> => del<void>(`${API_ENDPOINTS.panels}?id=${encodeURIComponent(id)}`),
  preview: (panel: PanelDef): Promise<PanelView> => post<PanelView>(API_ENDPOINTS.panelPreview, panel),
}
