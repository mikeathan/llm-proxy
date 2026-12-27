import type { LabPageMessage } from '../types/labFrame'

// How much room the picture of an experiment has (ADR-0200). In the page it is as high as the experiment asked for. On the full screen the page round the frame
// says how high that is, and the picture takes all that the rest of the experiment leaves of it.

/** What stands under the picture gets no more than this share: a page that is long below scrolls to it. */
const REST = 0.4

export function pictureHeight(own: number, room: number | null, rest: number): number {
  if (room === null) return own
  return Math.floor(rest <= room * REST ? room - rest : room)
}

/** Tells each time the page round the frame gives the picture another height, null for its own. */
export function hearRoom(run: (height: number | null) => void) {
  window.addEventListener('message', (e: MessageEvent) => {
    const said = e.data as LabPageMessage | null
    if (e.source !== window.parent || said?.type !== 'lab-room') return
    run(typeof said.height === 'number' && said.height > 0 ? said.height : null)
  })
}
