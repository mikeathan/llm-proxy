import { computed, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import type { FullLayout } from '../../types/ui'

const MAX_SCALE = 4
/** What fills a wide card is laid out narrower first, or there would be no room to draw it larger. */
const MAX_WIDTH = 520

/**
 * Shows one element on the whole screen without moving it in the page, so a frame in it keeps running (a moved frame is loaded again). `width` and `tall` are
 * what it is laid out as, `scale` how much larger that is drawn. `possible` is false where a browser has no such view (an iPhone).
 */
export function useFullScreen(root: Ref<HTMLElement | null>, stage: Ref<HTMLElement | null>, height: Ref<number>, layout: () => FullLayout = () => 'card') {
  const possible = document.fullscreenEnabled === true
  const full = ref(false)
  const before = ref(0)
  const room = ref({ width: 0, height: 0 })
  let sizes: ResizeObserver | undefined

  const fills = computed(() => full.value && room.value.width > 0 && layout() === 'room')
  const width = computed(() => (fills.value ? room.value.width : before.value))
  const scale = computed(() => {
    if (!full.value || fills.value || !before.value || !height.value || !room.value.width) return 1
    return Math.min(MAX_SCALE, Math.max(layout() === 'page' ? 1 : 0, Math.min(room.value.width / before.value, room.value.height / height.value)))
  })
  const tall = computed(() => {
    if (fills.value) return room.value.height
    return full.value && room.value.height && layout() === 'page' ? Math.min(height.value, room.value.height / scale.value) : height.value
  })

  async function enter() {
    const wide = stage.value?.clientWidth ?? 0
    before.value = layout() === 'card' ? Math.min(wide, MAX_WIDTH) : wide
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
  return { possible, full, fills, width, tall, scale, enter, leave }
}
