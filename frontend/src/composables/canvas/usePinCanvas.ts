import { ref } from 'vue'
import { DashboardService } from '../../services/dashboard/dashboardService'
import { DispatcherService } from '../../services/automation/dispatcherService'
import { KNOWN_CARD_IDS } from '../../components/dashboard/cardRegistry'
import { useToast } from '../useToast'
import { canvasPinPath, canvasPlacement, imagePlacement, withCanvasCard } from '../../domain/canvas'
import { reconcile, settleLayout } from '../../domain/dashboard'
import { CANVAS_PINNED_TOAST, CANVAS_PIN_FAILED, CANVAS_PIN_FULL } from '../../constants/canvas'
import { errorMessage } from '../../utils/errors'
import type { CanvasSource } from '../../types/canvas'

/** Counts successful pins. A dashboard already open holds the layout it read earlier, and saving that would drop the pin: it reads again when this changes. */
export const canvasPinCount = ref(0)

const KEY_LENGTH = 8
const RADIX = 36
const newKey = (): string => Math.random().toString(RADIX).slice(2, 2 + KEY_LENGTH).padEnd(KEY_LENGTH, '0')

/**
 * Pins a canvas from the assistant to the dashboard's Home: the source is written to a file in the workspace, and the card keeps only
 * that file's reference. The layout is read fresh and checked before anything is written, so a full dashboard leaves no stray file;
 * if the layout then fails to save, the file is removed again.
 */
export function usePinCanvas(workspace: () => string) {
  const toast = useToast()
  /** True when the canvas was pinned. */
  async function pin(canvas: CanvasSource): Promise<boolean> {
    const ws = workspace()
    const key = newKey()
    try {
      const stored = await DashboardService.layout()
      const layout = reconcile({ boards: stored.boards ?? [] }, KNOWN_CARD_IDS)
      const placement = canvasPlacement(key, canvas.kind, ws)
      const next = withCanvasCard(layout, placement)
      if (!next.ok) {
        toast.error(CANVAS_PIN_FULL)
        return false
      }
      const path = canvasPinPath(key, canvas.kind)
      await DispatcherService.writeWorkspaceFile(ws, path, canvas.source)
      try {
        // A board with sections needs every card in one: the pin arrives without a place.
        await DashboardService.save(settleLayout(next.layout))
      } catch (err) {
        await DispatcherService.deleteWorkspacePath(ws, path).catch(() => undefined)
        throw err
      }
      toast.success(CANVAS_PINNED_TOAST)
      canvasPinCount.value++
      return true
    } catch (err) {
      toast.error(errorMessage(err, CANVAS_PIN_FAILED))
      return false
    }
  }
  /** Pins a picture file the workspace already holds: nothing is written, the card keeps the file's reference. True when it was pinned. */
  async function pinImage(ws: string, file: string): Promise<boolean> {
    try {
      const stored = await DashboardService.layout()
      const layout = reconcile({ boards: stored.boards ?? [] }, KNOWN_CARD_IDS)
      const next = withCanvasCard(layout, imagePlacement(newKey(), ws, file))
      if (!next.ok) {
        toast.error(CANVAS_PIN_FULL)
        return false
      }
      await DashboardService.save(settleLayout(next.layout))
      toast.success(CANVAS_PINNED_TOAST)
      canvasPinCount.value++
      return true
    } catch (err) {
      toast.error(errorMessage(err, CANVAS_PIN_FAILED))
      return false
    }
  }
  return { pin, pinImage }
}
