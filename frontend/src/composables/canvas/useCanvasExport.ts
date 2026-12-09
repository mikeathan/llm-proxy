import { ref, type Ref } from 'vue'
import { CANVAS_EXPORT_FAILED, CANVAS_EXPORTS } from '../../constants/canvas'
import { exportCanvas, saveFile } from '../../utils/canvas/canvasExport'
import type { CanvasExportFormat, CanvasKind } from '../../types/canvas'
import { useToast } from '../useToast'

/** The exports a canvas offers and the one that does them: while one runs the others wait, and a failure is said, never silent. */
export function useCanvasExport(kind: Ref<CanvasKind>, source: Ref<string>, imageUrl: Ref<string | null>) {
  const toast = useToast()
  const busy = ref<CanvasExportFormat | null>(null)
  async function run(format: CanvasExportFormat): Promise<void> {
    if (busy.value || !imageUrl.value) return
    busy.value = format
    try {
      saveFile(await exportCanvas(kind.value, source.value, format, imageUrl.value))
    } catch {
      toast.error(CANVAS_EXPORT_FAILED)
    } finally {
      busy.value = null
    }
  }
  return { formats: CANVAS_EXPORTS, busy, run }
}
