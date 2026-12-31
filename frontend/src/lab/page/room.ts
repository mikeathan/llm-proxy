import type { LabFrameClock } from '../../types/lab'
import type { LabPageMessage } from '../../types/lab/frame'
import { handOverQuiet, quietText, widen } from './phoneRoom'

// How much room the picture of an experiment has (ADR-0200). In the page it is as high as the experiment asked for. On the full screen the page round the frame
// says how high that is, and the picture takes all that the rest of the experiment leaves of it.

/** What stands under the picture gets no more than this share: a page that is long below scrolls to it. */
const REST = 0.4

/** A picture never gets less than this for the sake of what is under it. */
const LEAST = 240

/** `room` is what the full screen has; `most`, in the page, is what leaves the inputs and the player in view with the picture, and with `grow` (a phone) the
 * picture takes all of that but what stands under it, though it asked for less (a phone, and a wide screen). */
export function pictureHeight(own: number, room: number | null, rest: number, most?: number, grow?: boolean): number {
  // On a phone the picture and what the experiment writes under it take just that much, so that the inputs and the player are in view below them.
  if (room === null && grow && most) return Math.max(LEAST, Math.floor(most - Math.min(rest, most * REST)))
  if (room === null) return most ? Math.min(own, Math.max(LEAST, most)) : own
  return Math.floor(rest <= room * REST ? room - rest : room)
}

/** Tells each time the page round the frame gives the picture another height, null for its own, or says how high it may be at most. On a phone it tells again
 * when what the experiment writes under the picture takes another room, for the picture to give it. */
export function hearRoom(run: (height: number | null, most?: number, grow?: boolean) => void) {
  let last: Parameters<typeof run> | null = null
  /** Only a page with one picture may grow it: two would each take its height from the other, to and fro. */
  const tell = () => run(last![0], last![1], last![2] && document.querySelectorAll('canvas').length < 2)
  /** The most room that was taken under the picture since the page said how much there is. The picture gives room when more is taken, and does not take it back:
   * a line of figures that comes and goes would have it jump with each. */
  let most = 0
  const under = () => document.body.getBoundingClientRect().height - (document.querySelector('canvas')?.clientHeight ?? 0)
  let figures: (() => void) | null = null
  let wide = false
  const quiet = (grown: boolean) => {
    widen(document, grown)
    const may = quietText(document, grown, wide)
    figures ??= handOverQuiet(document, (message) => window.parent.postMessage(message, '*'))
    figures()
    return may
  }
  window.addEventListener('message', (e: MessageEvent) => {
    const said = e.data as LabPageMessage | null
    if (e.source !== window.parent || said?.type !== 'lab-room') return
    const height = (v: unknown) => (typeof v === 'number' && v > 0 ? v : null)
    last = [height(said.height), height(said.most) ?? undefined, said.grow === true]
    // Before the room under the picture is measured.
    wide = said.wide === true
    if (!quiet(said.grow === true)) last[2] = false
    tell()
    most = under()
  })
  if (typeof ResizeObserver !== 'function') return
  // In the next picture: a height set from within the observer is an error the browser reports as the experiment's. The frame's own clock holds that back while
  // time stands still, so the real one is asked (clock.ts).
  const later = (globalThis as { labClock?: LabFrameClock }).labClock?.nextFrame ?? requestAnimationFrame
  let waits = false
  new ResizeObserver(() => {
    if (waits || !last?.[2]) return
    waits = true
    later(() => {
      waits = false
      // The page may have written more since, on a wide screen more than is taken from it.
      if (!quiet(true)) last![2] = false
      if (under() <= most && last![2]) return
      tell()
      most = under()
    })
  }).observe(document.body)
}
