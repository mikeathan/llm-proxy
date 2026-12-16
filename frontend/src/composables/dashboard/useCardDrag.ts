import { onBeforeUnmount, ref } from 'vue'
import { dropTarget, isSamePlace } from '../../domain/dropTarget'
import type { DropColumnRect, DropTarget } from '../../types/dashboard'

const START_DISTANCE_PX = 5
const EDGE_PX = 72
const MAX_SCROLL_PX = 18

interface Options {
  /** The columns and the cards in them as they are on screen now, without the card being dragged. */
  measure: (draggedId: string) => DropColumnRect[]
  /** Where the card stands now, so a drop back on the same place changes nothing. */
  current: (cardId: string) => { section: string; column: number; next: string | null } | null
  drop: (cardId: string, target: DropTarget) => void
}

/**
 * Drags one card with the pointer, for a mouse and for a finger alike (pointer events on the card's grip, which has `touch-action: none` so the page keeps
 * scrolling everywhere else). The drag starts after a few pixels of movement, shows a chip with the card's title at the pointer and the one place the card
 * would land (`target`), scrolls the page when the pointer is near the top or bottom edge (a phone stacks the sections into a long page), and drops on
 * release. Escape or a cancelled pointer drops nothing.
 */
export function useCardDrag({ measure, current, drop }: Options) {
  const dragging = ref<{ id: string; title: string; x: number; y: number } | null>(null)
  const target = ref<DropTarget | null>(null)
  let pending: { id: string; title: string; x: number; y: number } | null = null
  let lastY = 0
  let lastX = 0
  let frame = 0

  function aim() {
    if (!dragging.value) return
    target.value = dropTarget(measure(dragging.value.id), lastX, lastY)
  }
  function scrollNearEdges() {
    if (!dragging.value) return
    const height = window.innerHeight
    const speed = lastY < EDGE_PX ? -Math.ceil(((EDGE_PX - lastY) / EDGE_PX) * MAX_SCROLL_PX) : lastY > height - EDGE_PX ? Math.ceil(((lastY - (height - EDGE_PX)) / EDGE_PX) * MAX_SCROLL_PX) : 0
    if (speed) {
      window.scrollBy(0, speed)
      aim()
    }
    frame = requestAnimationFrame(scrollNearEdges)
  }
  function onMove(e: PointerEvent) {
    lastX = e.clientX
    lastY = e.clientY
    if (!dragging.value) {
      if (!pending || Math.hypot(e.clientX - pending.x, e.clientY - pending.y) < START_DISTANCE_PX) return
      dragging.value = { ...pending }
      frame = requestAnimationFrame(scrollNearEdges)
    }
    dragging.value = { ...dragging.value, x: e.clientX, y: e.clientY }
    aim()
  }
  function finish(dropIt: boolean) {
    const card = dragging.value
    const at = target.value
    stop()
    if (!dropIt || !card || !at) return
    const now = current(card.id)
    if (!now || !isSamePlace(at, now)) drop(card.id, at)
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
    target.value = null
  }

  /** Pressed on a card's grip. Only the main button (or a touch) starts it. */
  function start(e: PointerEvent, id: string, title: string) {
    if (e.button > 0 || dragging.value || pending) return
    pending = { id, title, x: e.clientX, y: e.clientY }
    lastX = e.clientX
    lastY = e.clientY
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onCancel)
    window.addEventListener('keydown', onKey)
  }
  onBeforeUnmount(stop)
  return { dragging, target, start, cancel: () => finish(false) }
}
