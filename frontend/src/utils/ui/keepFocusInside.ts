// A dialog that says aria-modal must keep Tab inside it: from the last control Tab goes to the first, Shift+Tab from the
// first goes to the last, and focus that has left the dialog is brought back. A control inside a folded area is not
// reachable, so it is skipped (the area's own summary is). Bind it as @keydown.tab="(e) => keepFocusInside(el, e)".

const FOCUSABLE = 'a[href], button:not([disabled]), summary, input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

function reachable(el: HTMLElement): boolean {
  const folded = el.closest('details:not([open])')
  return !folded || (el.tagName === 'SUMMARY' && el.parentElement === folded)
}

export function keepFocusInside(root: HTMLElement | null | undefined, e: KeyboardEvent): void {
  if (!root) return
  const stops = [...root.querySelectorAll<HTMLElement>(FOCUSABLE)].filter(reachable)
  const first = stops[0]
  const last = stops[stops.length - 1]
  if (!first || !last) return
  const at = document.activeElement
  if (!root.contains(at) || (e.shiftKey && at === first) || (!e.shiftKey && at === last)) {
    e.preventDefault()
    ;(e.shiftKey ? last : first).focus()
  }
}

/** keepFocusInside for the element the handler is bound on: `@keydown.tab="trapTab"` on the dialog itself. */
export function trapTab(e: KeyboardEvent): void {
  keepFocusInside(e.currentTarget instanceof HTMLElement ? e.currentTarget : null, e)
}
