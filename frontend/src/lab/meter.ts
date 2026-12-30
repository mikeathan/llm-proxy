// How fast a stage draws and how sharp, for a look at it on the device itself (the Speed switch of the view tools): no desktop says how a phone does.

/** Pictures this far apart were not drawn one after the other, and how much of them is timed before it is said. */
const PAUSE_MS = 400
const SAID_MS = 500

export function meterOf() {
  let tell: ((words: string) => void) | null = null
  let [sum, many] = [0, 0]
  return {
    timed(ms: number, ratio: number, sharpest: number) {
      if (!tell || !(ms > 0) || ms > PAUSE_MS) return
      sum += ms
      many++
      if (sum < SAID_MS) return
      tell(`${Math.round((many * 1000) / sum)} pictures a second · sharpness ${Number(ratio.toFixed(2))} of ${Number(sharpest.toFixed(2))}`)
      ;[sum, many] = [0, 0]
    },
    /** Says it from now on; gives back how to stop. */
    watch(to: (words: string) => void) {
      tell = to
      ;[sum, many] = [0, 0]
      to('Move the view to measure')
      return () => { tell = null }
    },
  }
}
