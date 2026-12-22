import { computed, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'

const MAX_SCALE = 4
/** What fills a wide card is laid out narrower first, or there would be no room to draw it larger. */
const MAX_WIDTH = 520

/**
 * Shows one element on the whole screen without moving it in the page, so a frame in it keeps running (a moved frame is loaded again). What is in `stage`
 * is laid out as in a card and drawn larger: `width` is that layout's, `scale` how much larger. `possible` is false where a browser has no such view (an iPhone).
 */
export function useFullScreen(root: Ref<HTMLElement | null>, stage: Ref<HTMLElement | null>, height: Ref<number>) {
  const possible = document.fullscreenEnabled === true
  const full = ref(false)
  const width = ref(0)
  const room = ref({ width: 0, height: 0 })
  let sizes: ResizeObserver | undefined

  const scale = computed(() => {
    if (!full.value || !width.value || !height.value || !room.value.width) return 1
    return Math.min(room.value.width / width.value, room.value.height / height.value, MAX_SCALE)
  })

  async function enter() {
    width.value = Math.min(stage.value?.clientWidth ?? 0, MAX_WIDTH)
    await root.value?.requestFullscreen().catch(() => { /* refused by the browser: the card stays as it is */ })
  }
  const leave = () => { if (document.fullscreenElement === root.value) void document.exitFullscreen() }
  const changed = () => { full.value = !!root.value && document.fullscreenElement === root.value }

  watch(full, (on) => {
    sizes?.disconnect()
    if (!on || !stage.value) return
    sizes = new ResizeObserver(([entry]) => { room.value = { width: entry.contentRect.width, height: entry.contentRect.height } })
    sizes.observe(stage.value)
  }, { flush: 'post' })
  onMounted(() => document.addEventListener('fullscreenchange', changed))
  onBeforeUnmount(() => {
    document.removeEventListener('fullscreenchange', changed)
    sizes?.disconnect()
  })
  return { possible, full, width, scale, enter, leave }
}
