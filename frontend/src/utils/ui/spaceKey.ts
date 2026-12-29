// Space plays and pauses, both on the Lab's page and inside an experiment's frame (keys pressed there never reach the page).

/** Where Space writes or chooses, and what is asked of the owner: it is left alone there. */
const OWN = 'textarea, select, input:not([type="range"]), [contenteditable]:not([contenteditable="false"]), [role="dialog"], [role="alertdialog"], [role="menu"]'
/** What Space presses by itself. */
const PRESSES = 'button, a[href], summary, [role="button"], [role="switch"]'
/** The keys that carry the focus to another control. */
const MOVES = /^(?:Tab|Arrow|Home$|End$)/

/**
 * Calls `toggle` on Space until the returned function is called. A button that was clicked keeps the focus, and Space would press it again: it plays instead.
 * One reached with the keyboard is pressed as always. A key something else has taken (preventDefault) is not looked at.
 */
export function watchSpace(toggle: () => void, listen: typeof window.addEventListener = window.addEventListener.bind(window)): () => void {
  // The button that was clicked, not whether a mouse or keys were used last: the keys that carry the focus into or out of a frame are heard on one side only.
  let clicked = document.activeElement?.closest(PRESSES) ?? null
  let taken = false
  function down(e: KeyboardEvent) {
    if (MOVES.test(e.key)) clicked = null
    if (e.key !== ' ' || e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return
    const at = e.target instanceof Element ? e.target : null
    const button = at?.closest(PRESSES)
    if (at?.closest(OWN) || (button && button !== clicked)) return
    e.preventDefault()
    taken = true
    if (!e.repeat) toggle()
  }
  // Some browsers press a button when the key comes up.
  function up(e: KeyboardEvent) {
    if (e.key === ' ' && taken) e.preventDefault()
    if (e.key === ' ') taken = false
  }
  const pointer = (e: Event) => { clicked = e.target instanceof Element ? e.target.closest(PRESSES) : null }
  listen('keydown', down)
  listen('keyup', up)
  listen('pointerdown', pointer, true)
  return () => {
    window.removeEventListener('keydown', down)
    window.removeEventListener('keyup', up)
    window.removeEventListener('pointerdown', pointer, true)
  }
}
