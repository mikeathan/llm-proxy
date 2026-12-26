import { motionScroll } from './motion'

/** How long a page may still be growing after the row a link named is drawn (other cards read their data later). */
const SETTLE_MS = 2500
/** The part of the screen above which a row is shown from its top instead of centred. */
const TALL = 0.6
const USER_MOVES = ['wheel', 'touchstart', 'keydown', 'pointerdown'] as const

/**
 * Brings a linked row into view and keeps it there while the page is still loading: a card that fills in later moves the row, or the page was too
 * short to scroll far enough. It stops at once when the person scrolls, presses a key or taps. Returns what stops it early.
 */
export function scrollToLinked(el: HTMLElement): () => void {
  // Measured each time: the row itself can grow too, and a tall one that is centred has its title above the screen.
  const block = (): ScrollLogicalPosition => (el.offsetHeight > window.innerHeight * TALL ? 'start' : 'center')
  el.scrollIntoView?.({ block: block(), behavior: motionScroll('smooth') })
  if (typeof ResizeObserver === 'undefined') return () => {}
  let first = true
  // An observer reports once when it starts; only what comes after is the page growing.
  const observer = new ResizeObserver(() => {
    if (first) first = false
    else el.scrollIntoView?.({ block: block(), behavior: 'auto' })
  })
  const stop = () => {
    clearTimeout(timer)
    observer.disconnect()
    for (const move of USER_MOVES) window.removeEventListener(move, stop)
  }
  const timer = setTimeout(stop, SETTLE_MS)
  for (const move of USER_MOVES) window.addEventListener(move, stop, { passive: true })
  observer.observe(document.body)
  return stop
}
