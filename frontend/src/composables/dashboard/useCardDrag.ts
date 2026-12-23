import { onBeforeUnmount, ref } from 'vue'

const START_DISTANCE_PX = 5
const EDGE_PX = 72
const MAX_SCROLL_PX = 18

interface Options {
  /** The pointer moved, or the page scrolled under it. Called once when the drag starts, too. */
  move: (x: number, y: number) => void
  /** The pointer was let go. Not called when the drag was given up. */
  drop: () => void
  /** The drag is over, dropped or given up. */
  end?: () => void
}

/**
 * Follows the pointer from a press on a card's grip or corner, for a mouse and for a finger alike (the handle has `touch-action: none`, so the page keeps
 * scrolling everywhere else). It starts after a few pixels of movement, so a tap stays a tap; it scrolls the page when the pointer is near the top or the
 * bottom edge; Escape or a cancelled pointer gives it up. What moves, and where it lands, belongs to the caller.
 */
export function useCardDrag({ move, drop, end }: Options) {
  const dragging = ref<string | null>(null)
  let pending: { id: string; x: number; y: number } | null = null
  let lastX = 0
  let lastY = 0
  let frame = 0

  function scrollNearEdges() {
    if (!dragging.value) return
    const height = window.innerHeight
    const speed = lastY < EDGE_PX ? -Math.ceil(((EDGE_PX - lastY) / EDGE_PX) * MAX_SCROLL_PX) : lastY > height - EDGE_PX ? Math.ceil(((lastY - (height - EDGE_PX)) / EDGE_PX) * MAX_SCROLL_PX) : 0
    if (speed) {
      window.scrollBy(0, speed)
      move(lastX, lastY)
    }
    frame = requestAnimationFrame(scrollNearEdges)
  }
  function onMove(e: PointerEvent) {
    lastX = e.clientX
    lastY = e.clientY
    if (!dragging.value) {
      if (!pending || Math.hypot(lastX - pending.x, lastY - pending.y) < START_DISTANCE_PX) return
      dragging.value = pending.id
      frame = requestAnimationFrame(scrollNearEdges)
    }
    move(lastX, lastY)
  }
  function finish(dropIt: boolean) {
    const moved = dragging.value !== null
    if (moved && dropIt) drop()
    stop()
    if (moved) end?.()
  }
  const onUp = () => finish(true)
  const onCancel = () => finish(false)
  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape') finish(false)
  }
  function stop() {
    cancelAnimationFrame(frame)
    window.removeEventListener('pointermove', onMove)
    window.removeEventListener('pointerup', onUp)
    window.removeEventListener('pointercancel', onCancel)
    window.removeEventListener('keydown', onKey)
    pending = null
    dragging.value = null
  }

  /** Pressed on a handle of card `id`. Only the main button (or a touch) starts it; false when it did not. */
  function start(e: PointerEvent, id: string): boolean {
    if (e.button > 0 || dragging.value || pending) return false
    pending = { id, x: e.clientX, y: e.clientY }
    lastX = e.clientX
    lastY = e.clientY
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onCancel)
    window.addEventListener('keydown', onKey)
    return true
  }
  onBeforeUnmount(stop)
  return { dragging, start }
}
