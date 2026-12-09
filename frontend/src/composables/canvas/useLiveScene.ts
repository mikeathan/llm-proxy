import { onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import { parseScene } from '../../utils/canvas/scene'
import { prefersReducedMotion } from '../../utils/motion'
import type { CanvasKind, LiveScene } from '../../types/canvas'

/**
 * Makes a scene live (liveScene) while its frame is on screen: it starts when the frame comes into view, pauses when it leaves, follows
 * a changed source on the same context, and ends when the frame goes away. When no context is free it waits for one; where none can be
 * had the still picture stays. `onHint` is called when a plain wheel is left to the page, so the owner can say how to zoom. `live` is set only once the view has drawn, and is null again whenever the view ends for any reason.
 */
export function useLiveScene(host: Ref<HTMLElement | null>, kind: Ref<CanvasKind>, source: Ref<string>, onHint?: () => void) {
  const live = shallowRef<LiveScene | null>(null)
  let onScreen = false
  let latest = 0
  let stopWaiting: (() => void) | null = null

  function end() {
    latest++
    stopWaiting?.()
    stopWaiting = null
    live.value?.end()
    live.value = null
  }

  async function ensure() {
    const el = host.value
    if (!el || !onScreen || live.value || kind.value !== 'scene') return
    const parsed = parseScene(source.value)
    if (!parsed.ok) return
    const mine = ++latest
    stopWaiting?.()
    stopWaiting = null
    try {
      const { startLive, waitForSlot } = await import('../../utils/canvas/liveScene')
      // The frame may have left the screen while the chunk loaded: a view started then would run unseen and never be evictable.
      if (mine !== latest || !onScreen) return
      let view: LiveScene | null = null
      view = startLive(el, parsed.scene, !prefersReducedMotion(), () => { if (live.value === view) live.value = null }, onHint)
      if (view) live.value = view
      else stopWaiting = waitForSlot(() => void ensure())
    } catch {
      // The still picture stays.
    }
  }

  const seen = typeof IntersectionObserver === 'function'
    ? new IntersectionObserver((entries) => {
      onScreen = entries[entries.length - 1]?.isIntersecting ?? false
      if (live.value) live.value.setOnScreen(onScreen)
      else if (onScreen) void ensure()
      else { latest++; stopWaiting?.(); stopWaiting = null }
    })
    : null
  // The frame element comes and goes with the drawing of the still: a new element, or none, ends the live view.
  watch(host, (el, old) => {
    if (old) seen?.unobserve(old)
    end()
    if (el) seen?.observe(el)
  }, { flush: 'post' })
  watch([kind, source], () => {
    if (kind.value !== 'scene') return end()
    const view = live.value
    if (!view) return void ensure()
    const parsed = parseScene(source.value)
    if (parsed.ok) view.setScene(parsed.scene)
    else end()
  }, { flush: 'post' })
  onBeforeUnmount(() => {
    seen?.disconnect()
    end()
  })
  return { live }
}
