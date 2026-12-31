import type { Vector2 } from 'three'
import { onTap } from './tap'
import type { LabFrameClock, LabPress, LabTouch } from '../../types/lab'

// stage.onPress: what a page does where its picture is tapped or clicked. It is told what is there and where, for a page that worked that out itself got it wrong
// in a picture of another size, and took the end of a drag that turned the view for a press.

type Run = (press: LabPress) => void

export function pressesOf(canvas: HTMLElement, { find, placeOf, wake }: { find: (at: Vector2, all?: boolean) => LabTouch | null; placeOf: (x: number, y: number) => Vector2; wake: () => void },
  clock = (globalThis as { labClock?: LabFrameClock }).labClock) {
  const runs: Run[] = []
  let taken = false
  const heard = (x: number, y: number) => {
    // One of the tools on the picture has the taps.
    if (taken) return
    const hit = find(placeOf(x, y), true)
    if (!hit) return
    const press: LabPress = { on: hit.on, at: hit.at, object: hit.object ?? hit.thing?.mesh ?? null, thing: hit.thing ?? null, index: hit.index ?? null }
    // It is the page's own code, which may set the camera, and the owner asked for it (hold.ts).
    const keep = (globalThis as { labHold?: (run: () => void, asked?: boolean) => void }).labHold ?? ((run: () => void) => run())
    for (const run of runs) try { keep(() => run(press), true) } catch (e) { globalThis.reportError(e) }
    if (clock && clock.time === 0 && !clock.seeking) clock.playing = true
    clock?.look(true)
    wake()
  }
  return {
    add(run: Run) {
      if (typeof run !== 'function') return
      runs.push(run)
      if (runs.length === 1) onTap(canvas, heard)
    },
    /** While a tool takes the taps, the page gets none. */
    take(on: boolean) { taken = on },
  }
}
