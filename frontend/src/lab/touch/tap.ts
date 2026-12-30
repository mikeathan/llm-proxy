import { quietly } from '../camera/ownerMoves'

// A tap on a canvas that is turned by a drag: a press that stayed where it was, by one finger alone. A finger wobbles more than a mouse.

const SLOP = { mouse: 4, touch: 12 }

/** Calls `run` for each tap, until what it gives back is called. While it listens, a double press is not the camera's (ownerMoves.ts). */
export function onTap(canvas: HTMLElement, run: (x: number, y: number) => void): () => void {
  const down = new Set<number>()
  let from: { id: number; x: number; y: number } | null = null
  const start = (e: PointerEvent) => {
    down.add(e.pointerId)
    from = down.size === 1 && !e.button ? { id: e.pointerId, x: e.clientX, y: e.clientY } : null
  }
  const end = (e: PointerEvent) => {
    down.delete(e.pointerId)
    const was = from
    if (was?.id !== e.pointerId) return
    from = null
    if (e.type === 'pointerup' && Math.hypot(e.clientX - was.x, e.clientY - was.y) <= (e.pointerType === 'touch' ? SLOP.touch : SLOP.mouse)) run(e.clientX, e.clientY)
  }
  const twice = (e: Event) => e.preventDefault()
  const heard: [string, (e: PointerEvent) => void, boolean][] = [['pointerdown', start, true], ['pointerup', end, false], ['pointercancel', end, false], ['dblclick', twice, true]]
  quietly(() => { for (const [name, on, first] of heard) canvas.addEventListener(name, on as EventListener, first) })
  return () => { for (const [name, on, first] of heard) canvas.removeEventListener(name, on as EventListener, first) }
}
