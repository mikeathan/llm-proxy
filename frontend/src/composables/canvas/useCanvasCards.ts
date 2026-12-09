import { h, defineComponent, markRaw, type Component } from 'vue'
import CanvasCard from '../../components/dashboard/cards/CanvasCard.vue'
import { toWorkspaceFile } from '../../router/routes'
import type { DashboardCanvasRef, DashboardCardDef, DashboardPlacement } from '../../types/dashboard'

// One component per pinned card, so the frame (which draws `def.component` with no props) mounts the card for that file and keeps it mounted.
const components = new Map<string, Component>()
function componentFor(id: string, canvas: DashboardCanvasRef): Component {
  const key = `${id}|${canvas.workspace}|${canvas.path}`
  let c = components.get(key)
  if (!c) {
    c = markRaw(defineComponent({ name: 'CanvasCardFor', setup: () => () => h(CanvasCard, { canvas }) }))
    components.set(key, c)
  }
  return c
}

/** The catalogue entry of a pinned canvas: an Assistant card whose arrow opens its file in the workspace. */
export function canvasCardDef(placement: DashboardPlacement): DashboardCardDef | null {
  const canvas = placement.canvas
  if (!canvas) return null
  return {
    id: placement.id, source: 'assistant', title: canvas.title, component: componentFor(placement.id, canvas), cols: placement.cols, rows: placement.rows,
    control: () => toWorkspaceFile(canvas.workspace, canvas.path),
  }
}
