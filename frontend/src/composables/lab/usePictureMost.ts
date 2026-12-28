import { onBeforeUnmount, onMounted, ref, watch } from "vue"
import { LAB_AROUND_PICTURE, LAB_BESIDE_FROM, LAB_PHONE_BELOW } from "../../constants/lab"

// How high the picture of an experiment may be for its inputs and its player to be in view with it, where the inputs stand under it. The frame cannot know
// this: only this page sees its window. Where there is room for more, nothing is said for an experiment without inputs, whose player stays at the foot of the
// window by itself. On a phone the picture takes all that is left, taller than the experiment asked for, inputs or none.

/** A tall set of inputs does not fit whatever the picture gives up, so it keeps this share of the window. */
const SHARE = 0.45

/** What is left for the picture in a window so high; nothing to say without inputs, but on a phone. */
export function pictureMost(window: number, inputs: number, player: number, phone = false): number | undefined {
  return inputs || phone ? Math.round(Math.max(window * SHARE, window - LAB_AROUND_PICTURE - inputs - player)) : undefined
}

/** `parts` are the inputs and the player as they are drawn now, `changed` something that is another when they are of another size: how many inputs there are,
 * and whether they are folded. It is measured when those or the window change, and not when the inputs grow by themselves: the Reset row of a first change
 * would shrink the picture and move the controls from under the finger. */
export function usePictureMost(parts: () => readonly (HTMLElement | undefined)[], changed: () => string) {
  const most = ref<number>()
  /** Whether the picture may be taller than the experiment asked for. */
  const grow = ref(false)
  function measure() {
    const [inputs, player] = parts().map((el) => (el instanceof HTMLElement ? el.offsetHeight : 0))
    grow.value = window.innerWidth < LAB_PHONE_BELOW
    most.value = window.innerWidth < LAB_BESIDE_FROM ? pictureMost(window.innerHeight, inputs ?? 0, player ?? 0, grow.value) : undefined
  }
  // One source each, compared one by one: a list built anew would differ every time an input moved.
  watch([() => parts()[0], () => parts()[1], changed], measure, { flush: "post" })
  let wide = window.innerWidth
  // A phone's browser changes the window's height by itself as its bars come and go, and the picture must hold still then. Turning the phone changes the width.
  function resized() {
    const same = window.innerWidth === wide
    wide = window.innerWidth
    if (!same || wide >= LAB_PHONE_BELOW) measure()
  }
  onMounted(() => {
    measure()
    window.addEventListener("resize", resized)
  })
  onBeforeUnmount(() => window.removeEventListener("resize", resized))
  return { most, grow }
}
