import { onBeforeUnmount, onMounted, ref, watch } from "vue"
import { LAB_AROUND_PICTURE, LAB_PHONE_BELOW, LAB_PLAYER_ROOM, LAB_WIDE_FROM } from "../../constants/lab"

// How high the picture of an experiment may be in this page. The frame cannot know this: only this page sees its window. On a phone and on a wide screen
// (where the inputs lie over the picture) it takes all that the window has left, taller than the experiment asked for, inputs or none. Between the two the
// inputs stand under it, and there is room to give up only for them.

/** A tall set of inputs does not fit whatever the picture gives up, so it keeps this share of the window. */
const SHARE = 0.45

/** What is left for the picture in a window so high; nothing to say without inputs, unless the picture is to `fill` it. */
export function pictureMost(window: number, inputs: number, player: number, fill = false): number | undefined {
  return inputs || fill ? Math.round(Math.max(window * SHARE, window - LAB_AROUND_PICTURE - inputs - player)) : undefined
}

/** `parts` are the inputs and the player as they are drawn now, `changed` something that is another when they are of another size: how many inputs there are,
 * and whether they are folded. It is measured when those or the window change, and not when the inputs grow by themselves: the Reset row of a first change
 * would shrink the picture and move the controls from under the finger. While a player is `coming` and not yet drawn, its height is set aside. */
export function usePictureMost(parts: () => readonly (HTMLElement | undefined)[], changed: () => string, coming: () => boolean = () => false) {
  const most = ref<number>()
  /** Whether the picture may be taller than the experiment asked for. */
  const grow = ref(false)
  /** A wide screen, where less is taken from under the picture than on a phone (lab/page/phoneRoom.ts). */
  const over = ref(false)
  function measure() {
    const [inputs, player] = parts().map((el) => (el instanceof HTMLElement ? el.offsetHeight : 0))
    const wide = window.innerWidth >= LAB_WIDE_FROM
    over.value = wide
    grow.value = wide || window.innerWidth < LAB_PHONE_BELOW
    most.value = pictureMost(window.innerHeight, wide ? 0 : (inputs ?? 0), player || (coming() ? LAB_PLAYER_ROOM : 0), grow.value)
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
  return { most, grow, wide: over }
}
