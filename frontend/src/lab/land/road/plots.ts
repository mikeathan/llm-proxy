import type { LabPlot, LabStreetMap } from '../../../types/lab/land'

// Plots along real streets (ADR-0231), as they are laid off when a town grows: each street has its own kind of house and its own line of fronts, and each plot its
// own width, now and then with a gap. By its place alone, so that it is the same town each time.

/** The streets people live in, by how wide they are, and how far from its bends and ends a house stands, in metres. */
const LIVED = { least: 5, most: 14 }
const END = 9
/** The kinds: how wide a plot is and by how much more, how far a front stands from the edge of the street, how much each differs from it, and how wide a house is. */
const KINDS = [
  { share: 0.4, plot: [15, 9], front: [7, 5], off: 2.4, wide: [1, 0.35], gaps: 0.1 },
  { share: 0.35, plot: [12.5, 3], front: [6.5, 2], off: 0.5, wide: [0.9, 0.12], gaps: 0.04 },
  { share: 0.25, plot: [22, 16], front: [9, 9], off: 5, wide: [1.05, 0.4], gaps: 0.22 },
] as const
const chance = (x: number, z: number, k: number) => { const v = Math.sin(x * 12.9898 + z * 78.233 + k * 37.719) * 43758.5453; return v - Math.floor(v) }

/** In a great city plots are so much narrower and fronts so much nearer to the street. */
const [CLOSER, NEARER] = [0.22, 0.45]
/** And built on behind the first row, so many metres farther back, where that is well off every other street. */
const BEHIND = { dense: 0.3, back: 19, off: 21, share: 0.75 }

/** `built`: how closely houses stand at a place, and `dense`, how closely the city as a whole is built, both 0 to 1. All in metres from the middle of the map. */
export function plotsOf({ lines }: Pick<LabStreetMap, 'lines'>, built: (x: number, z: number) => number, dense = 0, off: (x: number, z: number) => number = () => 0): LabPlot[] {
  const out: LabPlot[] = []
  for (const { width, line } of lines) {
    if (width < LIVED.least || width > LIVED.most) continue
    const [sx, sz] = [Math.round(line[0]! / 40), Math.round(line[1]! / 40)]
    let pick = chance(sx, sz, 1)
    const kind = KINDS.find((k) => (pick -= k.share) < 0) ?? KINDS[0]
    for (const side of [1, -1]) {
      const front = width / 2 + kind.front[0] + kind.front[1] * chance(sx, sz, 3 + side) * (1 - NEARER * dense)
      let [next, from] = [END, 0]
      for (let i = 0; i + 3 < line.length; i += 2) {
        const [ax, az, bx, bz] = [line[i]!, line[i + 1]!, line[i + 2]!, line[i + 3]!]
        const long = Math.hypot(bx - ax, bz - az)
        if (!long) continue
        const [ux, uz] = [(bx - ax) / long, (bz - az) / long]
        while (next < from + long) {
          const [px, pz] = [ax + ux * (next - from), az + uz * (next - from)]
          const plot = (kind.plot[0] + kind.plot[1] * chance(px, pz, 5) * (1 - dense)) * (1 - CLOSER * dense)
          const back = front + kind.off * (chance(px, pz, 6) - 0.5)
          const [x, z] = [px + ux * (plot / 2) - uz * side * back, pz + uz * (plot / 2) + ux * side * back]
          const much = built(x, z)
          if (chance(px, pz, 7) < Math.min(1, much * 1.3) * (1 - kind.gaps * (1 - dense)) && much > 0) out.push({ x, z, built: much, turn: Math.atan2(-uz, ux) + (side > 0 ? Math.PI : 0), wide: kind.wide[0] + kind.wide[1] * chance(px, pz, 8) })
          const [rx, rz] = [x - uz * side * BEHIND.back, z + ux * side * BEHIND.back]
          if (dense > BEHIND.dense && much > 0 && chance(px, pz, 9) < BEHIND.share && off(rx, rz) > BEHIND.off) out.push({ x: rx, z: rz, built: much, turn: Math.atan2(-uz, ux), wide: kind.wide[0] + kind.wide[1] * chance(px, pz, 10) })
          next += plot
        }
        from += long
      }
    }
  }
  return out
}
