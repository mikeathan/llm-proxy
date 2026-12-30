import { clockOf } from './page/clock'
import { handOverNotes } from './page/notes'
import { answerPictures } from './stage/picture'
import { watchSpace } from '../utils/ui/spaceKey'
import type { LabClock, LabPlayerOrder } from '../types/lab'

// The frame's end of the Lab's player (ADR-0188; the page's end is composables/lab/usePlayer.ts). It is the first part of the library to run: it takes the
// clocks over before the experiment has any, tells the page how far the time has got, and does what the player asks. Only seconds and yes or no go out.

const TELL_MS = 100
/** Taken before the library notes what a page listens for (ownerMoves.watchListeners), so that Space here does not count as the page's own keys. */
const listen = window.addEventListener.bind(window)
/** A page's own buttons for what the player does, by all that is written on them. A button that says Play or Start is not one: its page waits for it. */
const PAUSE = /^pause$/i
const AGAIN = /^(?:start again|restart|replay)$/i

const words = (b: Element) => (b.textContent ?? '').replace(/[^\p{L}\p{N} ]/gu, '').trim()
const movesByStyle = () => document.getAnimations().filter((a) => !(a instanceof CSSTransition))

const clock = clockOf(window, () => movesByStyle().length > 0)
// A page says with onRestart how it starts again, so that what was set on it stays.
Object.assign(globalThis, { labClock: clock, onRestart: clock.onRestart })

answerPictures()

let again: HTMLButtonElement | null = null
let settled = false
/** Experiments made before the player have a second Pause and Start again right above it: they are put out of sight, and the player's own presses the latter,
 * which keeps what the owner has set on the page's sliders. */
function takeOverButtons() {
  for (const b of document.querySelectorAll('button')) {
    const [pauses, restarts] = [PAUSE.test(words(b)), AGAIN.test(words(b))]
    if (!pauses && !restarts) continue
    b.style.setProperty('display', 'none', 'important')
    if (restarts) again ??= b
  }
}

let told = ''
let toldAt = -Infinity
let toldTime = 0
function tell(real: number) {
  const { time, playing, seeking, moves } = clock
  const how = `${playing}/${seeking}`
  if (how === told && real - toldAt < TELL_MS) return
  // Movement by style has no loop to hold, so its own speed is set.
  const rate = playing || seeking ? clock.speed : 0
  if (moves) for (const a of movesByStyle()) if (a.playbackRate !== rate) a.playbackRate = rate
  const said: LabClock = { time, playing, seeking, moves, restarts: clock.restarts || !!again, fresh: !told }
  if (how !== told || time !== toldTime) window.parent.postMessage({ type: 'widget-clock', ...said }, '*')
  told = how
  toldTime = time
  toldAt = real
}
clock.onPicture((real) => {
  if (!settled) {
    settled = true
    if (clock.moves) {
      takeOverButtons()
      // Put on only now, after the page's own listeners, so that a page that takes Space for itself is heard first.
      watchSpace(() => {
        clock.playing = !clock.playing
        clock.goTo(null)
        toldAt = -Infinity
      }, listen)
    }
    handOverNotes(document, (message) => window.parent.postMessage(message, '*'))
  }
  tell(real)
})

window.addEventListener('message', (e: MessageEvent) => {
  if (e.source !== window.parent || e.data?.type !== 'lab-player') return
  const asked = e.data as LabPlayerOrder
  if (asked.again) {
    if (clock.restarts) clock.restart()
    else again?.click()
    clock.zero()
    clock.look()
  }
  if (asked.speed) clock.speed = asked.speed
  if (asked.playing !== undefined) clock.playing = asked.playing
  // Play and Pause end a hurry to some place; a new speed does not.
  if (asked.seek !== undefined || asked.playing !== undefined) clock.goTo(asked.seek ?? null)
  toldAt = -Infinity
})

// A change made by hand is seen at once while time stands still, and a press on one of the page's own buttons, before it was ever played, is a wish to see it go.
const dragging = (e: Event) => e.type !== 'pointermove' || (e as PointerEvent).buttons > 0
/** An input of the page's own was moved or pressed: a stage that reads it as it steps shows that too. The tools on the picture are not the page's. */
const ownInput = (e: Event) => ['click', 'input', 'change'].includes(e.type) && e.target instanceof Element && !!e.target.closest('button, input, select, textarea') && !e.target.closest('[data-lab-own]')
for (const name of ['click', 'input', 'change', 'keydown', 'pointerdown', 'pointermove', 'pointerup']) {
  window.addEventListener(name, (e) => { if (dragging(e)) clock.look(ownInput(e)) }, { capture: true, passive: true })
}
window.addEventListener('click', (e) => {
  const button = e.isTrusted && e.target instanceof Element && e.target.closest('button')
  if (button && !button.closest('[data-lab-own]') && clock.time === 0 && !clock.seeking) clock.playing = true
}, true)
