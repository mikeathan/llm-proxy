// How many pixels a stage draws for each of the page's, so that a computer that cannot keep up shows a coarser picture and not a jerky one (ADR-0188).

/** Pictures that are timed together, how long one may take on average, and what the number of pixels goes down by when they take longer. */
const TIMED = 40
const SLOW_MS = 28
const FEWER = 0.75
const LEAST_RATIO = 0.5
/** When even the fewest pixels save less than this share of the time, they were not what was slow, as on a screen of 30 pictures a second: they are given back.
 * One step alone proves nothing, since a screen shows a picture only at its own beat. */
const SAVED = 0.1
/** Pictures this quick, for so many timed lots, say that what was slow is over (a blast, a city that fell): some pixels are given back, once. */
const QUICK_MS = 20
const CALM = 8
/** A gap this long is a page that was away, not a slow picture. */
const AWAY_MS = 400

/** Told how long each picture took, gives back the ratio to draw the next one with. */
export function paceOf(start: number): (ms: number) => number {
  let ratio = start
  let took: number[] = []
  let calm = 0
  let raised = false
  let first = 0
  let settled = false
  return (ms) => {
    if (settled || ms > AWAY_MS) return ratio
    took.push(ms)
    if (took.length < TIMED) return ratio
    // The one in the middle: a single picture that hung says nothing about the others.
    const each = took.sort((a, b) => a - b)[TIMED / 2]!
    took = []
    calm = each <= QUICK_MS ? calm + 1 : 0
    if (calm >= CALM && ratio < start && !raised) {
      raised = true
      ratio = Math.min(start, ratio / FEWER)
    }
    if (each <= SLOW_MS) return ratio
    first ||= each
    if (ratio > LEAST_RATIO) ratio = Math.max(LEAST_RATIO, ratio * FEWER)
    else {
      settled = true
      if (each > first * (1 - SAVED)) ratio = start
    }
    return ratio
  }
}
