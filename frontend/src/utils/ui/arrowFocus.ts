// Arrow-key movement through a list of controls (a menu or a sheet of links): Down/Right go to the next, Up/Left to the
// previous (both wrap), Home and End to the first and last. Bind it as @keydown="arrowFocus" on the container; `selector`
// names the controls that take part. Disabled controls are skipped. Nothing else is touched, so Tab and typing keep working.

const MOVE: Record<string, number> = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }
const DEFAULT_ITEMS = 'a[href], button:not([disabled])'

export function arrowFocus(e: KeyboardEvent, selector: string = DEFAULT_ITEMS): void {
  const root = e.currentTarget instanceof HTMLElement ? e.currentTarget : null
  if (!root) return
  const items = [...root.querySelectorAll<HTMLElement>(selector)]
  if (!items.length) return
  const at = items.indexOf(document.activeElement as HTMLElement)
  let next: number
  if (e.key === 'Home') next = 0
  else if (e.key === 'End') next = items.length - 1
  else if (e.key in MOVE) next = at < 0 ? (MOVE[e.key]! > 0 ? 0 : items.length - 1) : (at + MOVE[e.key]! + items.length) % items.length
  else return
  e.preventDefault()
  items[next]!.focus()
}
