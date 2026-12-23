import { onBeforeUnmount, ref, watch, type Ref } from "vue"

// A horizontally scrolling strip (the Settings tabs on a phone) has more to show
// when an end is not in view; the caller fades that edge so the cut-off reads as
// "keep scrolling" and not as a clipped label. Listeners and the observer are
// removed with the component.
const EDGE_TOLERANCE_PX = 4

export function useScrollEdges(target: Ref<HTMLElement | null>) {
  const moreBefore = ref(false)
  const moreAfter = ref(false)
  let observer: ResizeObserver | null = null

  function update() {
    const el = target.value
    moreBefore.value = !!el && el.scrollLeft > EDGE_TOLERANCE_PX
    moreAfter.value = !!el && el.scrollLeft + el.clientWidth < el.scrollWidth - EDGE_TOLERANCE_PX
  }

  function release(el: HTMLElement | null | undefined) {
    el?.removeEventListener("scroll", update)
    observer?.disconnect()
    observer = null
  }

  // The strip may appear after the component does (a table whose rows are still loading), so it is followed rather than read once.
  watch(target, (el, was) => {
    release(was)
    update()
    if (!el) return
    el.addEventListener("scroll", update, { passive: true })
    if (typeof ResizeObserver !== "undefined") {
      observer = new ResizeObserver(update)
      observer.observe(el)
      if (el.firstElementChild) observer.observe(el.firstElementChild) // its content growing changes what is cut off, not its own size
    }
  }, { immediate: true, flush: "post" })

  onBeforeUnmount(() => release(target.value))

  return { moreBefore, moreAfter, update }
}
