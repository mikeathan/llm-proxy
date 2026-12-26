import { onBeforeUnmount, onMounted, watch, type Ref } from 'vue'

interface Box { left: number; top: number; width: number; height: number }

/**
 * Where a bar at the foot of the window goes while the page is zoomed in with two fingers. `sticky` holds it at the foot of the whole window, of which only a
 * part is then seen. `bar` is where it stands by itself, `within` what it belongs to, `seen` the part that is seen, `zoom` how much larger that is shown.
 * Null where the bar stays as it is: no zoom, or nothing of what it belongs to is seen.
 */
export function placeWhenZoomed(bar: Box, within: Box, seen: Box, zoom: number): { x: number; y: number; scale: number } | null {
  if (zoom <= 1.01) return null
  const scale = 1 / zoom
  const foot = Math.min(seen.top + seen.height, bar.top + bar.height)
  const top = foot - bar.height * scale
  if (top < seen.top || within.top > top) return null
  return { x: seen.left + (seen.width - bar.width * scale) / 2 - bar.left, y: top - bar.top, scale }
}

/** Keeps a sticky bar in the part of the page that is seen, as large as it was, while the page is zoomed in. `still` leaves it alone (on the full screen). */
export function useSeenWhenZoomed(bar: Ref<HTMLElement | null>, still: () => boolean): void {
  const view = window.visualViewport
  let waits = 0

  function place() {
    waits = 0
    const el = bar.value
    if (!el?.parentElement || !view) return
    if (view.scale <= 1.01 && !el.style.transform) return
    // Measured where it stands by itself.
    el.style.transform = ''
    const to = still() ? null : placeWhenZoomed(el.getBoundingClientRect(), el.parentElement.getBoundingClientRect(), { left: view.offsetLeft, top: view.offsetTop, width: view.width, height: view.height }, view.scale)
    if (!to) return
    el.style.transformOrigin = '0 0'
    el.style.transform = `translate(${to.x}px, ${to.y}px) scale(${to.scale})`
  }
  const soon = () => { waits ||= requestAnimationFrame(place) }

  watch(still, soon, { flush: 'post' })
  onMounted(() => {
    view?.addEventListener('resize', soon)
    view?.addEventListener('scroll', soon)
    // The page may scroll in a box of its own, whose scrolls do not bubble.
    window.addEventListener('scroll', soon, { capture: true, passive: true })
    soon()
  })
  onBeforeUnmount(() => {
    cancelAnimationFrame(waits)
    view?.removeEventListener('resize', soon)
    view?.removeEventListener('scroll', soon)
    window.removeEventListener('scroll', soon, { capture: true })
  })
}
