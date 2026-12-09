import { onBeforeUnmount, ref, watch, type Ref } from 'vue'
import { canvasImage } from '../../utils/canvas/canvasImage'
import { SCENE_TURN_STEP } from '../../constants/canvas'
import type { CanvasKind } from '../../types/canvas'

const FULL_TURN = 360

/**
 * The picture of one canvas, drawn when its kind or source changes. An answer that is still being written changes the source
 * often, so only the latest request may set the result (an older, slower one is dropped), and nothing is set after unmount.
 */
export function useCanvasImage(kind: Ref<CanvasKind>, source: Ref<string>) {
  const url = ref<string | null>(null)
  const problem = ref<string | null>(null)
  const note = ref<string | null>(null)
  const drawing = ref(true)
  const turn = ref(0)
  let latest = 0
  let alive = true
  onBeforeUnmount(() => { alive = false })

  async function draw() {
    const mine = ++latest
    drawing.value = true
    const image = await canvasImage(kind.value, source.value, turn.value)
    if (!alive || mine !== latest) return
    url.value = image.ok ? image.url : null
    problem.value = image.ok ? null : image.problem
    note.value = image.ok ? image.note ?? null : null
    drawing.value = false
  }

  watch([kind, source], () => { turn.value = 0; void draw() }, { immediate: true })
  /** Turns a scene's view by one step (negative: the other way), then draws it. */
  function rotate(direction: 1 | -1) {
    turn.value = (turn.value + direction * SCENE_TURN_STEP + FULL_TURN) % FULL_TURN
    void draw()
  }
  return { url, problem, note, drawing, turn, rotate }
}
