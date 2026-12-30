// How many pixels a stage draws for each of the page's, so that a computer that cannot keep up shows a coarser picture and not a jerky one (ADR-0188).

/** Pictures that are timed together, how long one may take on average, and what the number of pixels goes down by when they take longer. */
const TIMED = 40
/** Slow pictures are judged sooner: by those of so many milliseconds, if there are at least so many of them. */
const ENOUGH = { ms: 3000, pictures: 7 }
const SLOW_MS = 28
const FEWER = 0.75
const LEAST_RATIO = 0.5
/** When even the fewest pixels save less than this share of the time, they were not what was slow, as on a screen of 30 pictures a second: they are given back.
 * One step alone proves nothing, since a screen shows a picture only at its own beat. */
const SAVED = 0.1
/** Pictures this quick, for so many timed lots, say that what was slow may be over (a blast, a city that fell): some pixels are given back. Each time that
 * turns out wrong, it waits twice as long before the next try, so that the picture does not swing. */
const QUICK_MS = 20
const CALM = 8
const LONGEST_WAIT = 128
/** A gap this long is a page that was away, not a slow picture, unless another follows it at once; the longest always is. */
const AWAY_MS = 400
const GONE_MS = 2500

/** What a phone starts with while it moves: its screen is so fine that the difference is slight, and nearly half the pixels are saved. A picture at rest has all. */
const PHONE_START = 1.5
export const startOf = (sharpest: number, small: boolean) => (small ? Math.min(PHONE_START, sharpest) : sharpest)

/** Told how long each picture took, gives back the ratio to draw the next one with. It may go above `start`, up to `sharpest`, where pictures are quick. */
export function paceOf(start: number, sharpest = start): (ms: number) => number {
  let ratio = start
  let took: number[] = []
  let calm = 0
  let wait = CALM
  let tried = false
  let first = 0
  /** Whether the fewest pixels have been found to help. */
  let helped = false
  let settled = false
  let long = false
  let sum = 0
  return (ms) => {
    const again = long
    long = ms > AWAY_MS
    if (settled || ms > GONE_MS || (long && !again)) return ratio
    took.push(ms)
    sum += ms
    if (took.length < TIMED && (sum < ENOUGH.ms || took.length < ENOUGH.pictures)) return ratio
    // The one in the middle: a single picture that hung says nothing about the others.
    const each = took.sort((a, b) => a - b)[took.length >> 1]!
    took = []
    sum = 0
    calm = each <= QUICK_MS ? calm + 1 : 0
    if (calm >= wait && ratio < sharpest) {
      calm = 0
      tried = true
      ratio = Math.min(sharpest, ratio / FEWER)
      // Back at all of them: the next slow spell is judged by itself.
      if (ratio === sharpest) [first, helped] = [0, false]
      return ratio
    }
    if (each <= SLOW_MS) {
      tried = false
      return ratio
    }
    if (tried) wait = Math.min(LONGEST_WAIT, wait * 2)
    tried = false
    first ||= each
    if (ratio > LEAST_RATIO) ratio = Math.max(LEAST_RATIO, ratio * FEWER)
    else if (!helped) {
      helped = each <= first * (1 - SAVED)
      // Fewer of them did not help: they are given back for good, as on a screen that shows 30 pictures a second.
      if (!helped) [settled, ratio] = [true, start]
    }
    return ratio
  }
}
