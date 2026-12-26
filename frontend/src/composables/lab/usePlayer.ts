import { computed, ref } from 'vue'
import { LAB_SPANS } from '../../constants/lab'
import type { LabClock, LabPlayerOrder } from '../../types/lab'

interface Frame { order: (asked: LabPlayerOrder) => void; restart: () => void }

/**
 * Plays an experiment that runs in the closed frame: its clock (src/lab/player.ts) tells how far it has got and is asked to play, wait, hurry or go to a place.
 * Time there only goes forward, so an earlier place is reached by starting again and hurrying: by the experiment's own Start again when it has one, which keeps
 * what was set on its page, otherwise with the frame made afresh.
 */
export function usePlayer(frame: () => Frame | null) {
  const clock = ref<LabClock | null>(null)
  const speed = ref(1)
  const furthest = ref(0)
  /** What a frame that is being made afresh is to do once it is there. */
  let next: LabPlayerOrder | null = null

  const span = computed(() => LAB_SPANS.find((s) => s > furthest.value) ?? Math.ceil(furthest.value))

  function heard(said: LabClock): void {
    clock.value = said
    furthest.value = Math.max(furthest.value, said.time)
    if (!said.fresh) return
    if (said.moves) frame()?.order({ speed: speed.value, ...next })
    next = null
  }
  function ask(asked: LabPlayerOrder): void {
    frame()?.order(asked)
    // Shown at once: the frame's own word follows a moment later.
    if (clock.value && asked.playing !== undefined) clock.value = { ...clock.value, playing: asked.playing }
  }
  function rewind(then: LabPlayerOrder): void {
    if (clock.value?.restarts) return ask({ again: true, ...then })
    next = then
    clock.value = null
    frame()?.restart()
  }

  const toggle = () => ask({ playing: !clock.value?.playing })
  const again = () => rewind({ playing: !!clock.value?.playing })
  function goTo(seconds: number): void {
    const playing = !!clock.value?.playing
    if (seconds >= (clock.value?.time ?? 0)) ask({ playing, seek: seconds })
    else rewind({ playing, seek: seconds })
  }
  function setSpeed(value: number): void {
    speed.value = value
    ask({ speed: value })
  }
  return { clock, speed, furthest, span, heard, toggle, again, goTo, setSpeed }
}
