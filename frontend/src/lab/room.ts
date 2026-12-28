import type { LabPageMessage } from '../types/labFrame'

// How much room the picture of an experiment has (ADR-0200). In the page it is as high as the experiment asked for. On the full screen the page round the frame
// says how high that is, and the picture takes all that the rest of the experiment leaves of it.

/** What stands under the picture gets no more than this share: a page that is long below scrolls to it. */
const REST = 0.4

/** A picture never gets less than this for the sake of what is under it. */
const LEAST = 240

/** `room` is what the full screen has; `most`, in the page, is what leaves the inputs and the player in view with the picture. */
export function pictureHeight(own: number, room: number | null, rest: number, most?: number): number {
  if (room === null) return most ? Math.min(own, Math.max(LEAST, most)) : own
  return Math.floor(rest <= room * REST ? room - rest : room)
}

/** Tells each time the page round the frame gives the picture another height, null for its own, or says how high it may be at most. */
export function hearRoom(run: (height: number | null, most?: number) => void) {
  window.addEventListener('message', (e: MessageEvent) => {
    const said = e.data as LabPageMessage | null
    if (e.source !== window.parent || said?.type !== 'lab-room') return
    const height = (v: unknown) => (typeof v === 'number' && v > 0 ? v : null)
    run(height(said.height), height(said.most) ?? undefined)
  })
}
