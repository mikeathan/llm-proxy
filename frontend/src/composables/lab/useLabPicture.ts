import { onBeforeUnmount } from 'vue'
import { LAB_PICTURE_MS, LAB_PICTURE_SIZES } from '../../constants/lab'
import { redraw } from '../../utils/canvas/redraw'
import type { LabPageMessage } from '../../types/lab/frame'

/**
 * Asks the frame of an experiment for its picture (ADR-0206; the frame's end is src/lab/stage/picture.ts). The answer comes from code the owner did not write, so it is only ever
 * drawn anew here, and what is kept, saved or sent is this page's own copy. Null when the experiment has no picture, or does not answer.
 */
export function useLabPicture(tell: (message: LabPageMessage) => void) {
  let last = 0
  const waiting = new Map<number, (url: string) => void>()
  const answer = (ask: number, url: string) => {
    waiting.get(ask)?.(url)
    waiting.delete(ask)
  }
  async function take(use: keyof typeof LAB_PICTURE_SIZES): Promise<Blob | null> {
    const { side, type, quality } = LAB_PICTURE_SIZES[use]
    const ask = ++last
    const timer = setTimeout(() => answer(ask, ''), LAB_PICTURE_MS)
    const url = await new Promise<string>((done) => {
      waiting.set(ask, done)
      tell({ type: 'lab-picture', ask, width: side })
    })
    clearTimeout(timer)
    return url ? redraw(url, side, type, quality).catch(() => null) : null
  }
  onBeforeUnmount(() => { for (const ask of [...waiting.keys()]) answer(ask, '') })
  return { take, heard: answer }
}
