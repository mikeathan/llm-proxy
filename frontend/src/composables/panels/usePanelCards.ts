import { h, defineComponent, markRaw, ref, type Component } from 'vue'
import PanelCard from '../../components/dashboard/cards/PanelCard.vue'
import { PanelsService } from '../../services/agents/panelsService'
import { panelCardCols, panelCardId } from '../../domain/panels'
import { useWidgetMemory } from './useWidgetMemory'
import { toAgentsTools } from '../../router/routes'
import type { DashboardCardDef } from '../../types/dashboard'
import type { PanelDef } from '../../types/panels'

/** The title a placed panel card shows before the list is read, or after its panel was removed. */
export const PANEL_FALLBACK_TITLE = 'Panel'

// One component per panel id, so the frame (which draws `def.component` with no props) mounts the card for that panel and keeps it mounted.
const components = new Map<string, Component>()
function componentFor(id: string): Component {
  let c = components.get(id)
  if (!c) {
    c = markRaw(defineComponent({ name: 'PanelCardFor', setup: () => () => h(PanelCard, { panelId: id }) }))
    components.set(id, c)
  }
  return c
}

/** The catalogue entry of one panel's card: an Agents card, as wide as what it shows (panelCardCols), whose arrow opens where panels are listed. */
export function panelCardDef(panel: Pick<PanelDef, 'id' | 'title' | 'pieces' | 'actions' | 'widget'>): DashboardCardDef {
  return {
    id: panelCardId(panel.id), source: 'agents', title: panel.title, component: componentFor(panel.id), cols: panelCardCols(panel), rows: 1,
    control: () => toAgentsTools('panels'),
  }
}

const panels = ref<PanelDef[]>([])

/**
 * The panels the owner saved, as dashboard cards. The list is read once per page load; if it cannot be read the cards already on a board still
 * draw (each reads its own data), only the catalogue cannot offer them.
 */
export function usePanelCards() {
  /** True when the list was read: only then does a panel missing from it mean it is gone. */
  async function load(): Promise<boolean> {
    try {
      const answer = await PanelsService.list()
      panels.value = answer.panels ?? []
      // With panels switched off the list says nothing about which widgets there are.
      if (answer.enabled) useWidgetMemory().tidy(panels.value.map((p) => p.id))
      return true
    } catch {
      // The placed cards still show; the catalogue just has no panels to offer.
      return false
    }
  }
  const defs = (): DashboardCardDef[] => panels.value.map(panelCardDef)
  return { panels, load, defs }
}
