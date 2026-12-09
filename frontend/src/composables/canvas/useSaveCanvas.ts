import { DispatcherService } from '../../services/automation/dispatcherService'
import { canvasPinPath } from '../../domain/canvas'
import { CANVAS_SAVE_FAILED, CANVAS_SAVED_TOAST } from '../../constants/canvas'
import { errorMessage } from '../../utils/errors'
import type { CanvasSource } from '../../types/canvas'
import { useToast } from '../useToast'

const KEY_LENGTH = 8
const RADIX = 36
const newKey = (): string => Math.random().toString(RADIX).slice(2, 2 + KEY_LENGTH).padEnd(KEY_LENGTH, '0')

/** Saves a canvas from an answer to a file in the workspace (canvases/<key>.scene.json, .svg or .mmd), with no dashboard card: the file viewer opens it, and a later message can name it. Answers the path, or null when it failed. */
export function useSaveCanvas(workspace: () => string) {
  const toast = useToast()
  async function save(canvas: CanvasSource): Promise<string | null> {
    const path = canvasPinPath(newKey(), canvas.kind)
    try {
      await DispatcherService.writeWorkspaceFile(workspace(), path, canvas.source)
      toast.success(CANVAS_SAVED_TOAST(path))
      return path
    } catch (err) {
      toast.error(errorMessage(err, CANVAS_SAVE_FAILED))
      return null
    }
  }
  return { save }
}
