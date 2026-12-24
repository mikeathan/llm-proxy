import { onBeforeUnmount, onMounted, ref, type Ref } from 'vue'

/** The width of an element in whole pixels, followed as it changes; `fallback` until it is on screen (and where the browser cannot watch it). */
export function useElementWidth(el: Ref<HTMLElement | null>, fallback: number): Ref<number> {
  const width = ref(fallback)
  let watcher: ResizeObserver | null = null
  const read = () => {
    const now = Math.round(el.value?.clientWidth ?? 0)
    if (now > 0) width.value = now
  }
  onMounted(() => {
    read()
    if (!el.value || typeof ResizeObserver === 'undefined') return
    watcher = new ResizeObserver(read)
    watcher.observe(el.value)
  })
  onBeforeUnmount(() => watcher?.disconnect())
  return width
}
