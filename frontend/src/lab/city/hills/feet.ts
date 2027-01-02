import type { CitySolid } from '../../../types/lab/city'
import type { CityFoot } from '../../../types/lab/hills'

// How a house stands on a slope (ADR-0229): dug into it a little on its high side, and on walls that go down to the ground on its low side, as houses are.

/** How deep a house is dug in at the most: in metres, and as a share of its height. */
const DUG = { most: 2.5, share: 0.3 }
/** Its walls go on so far under the ground, in metres: the ground between two points of its outline is not looked at. */
const UNDER = 0.6

export function footOf({ x, z, height, parts }: CitySolid, riseAt: (x: number, z: number) => number): CityFoot {
  let [low, high] = [riseAt(x, z), riseAt(x, z)]
  const look = (px: number, pz: number) => { const y = riseAt(px, pz); low = Math.min(low, y); high = Math.max(high, y) }
  for (const { rings: [ring], base } of parts) {
    if (base > 0) continue
    for (let i = 0; i < ring!.length; i += 2) {
      const [a, b, c, d] = [ring![i]!, ring![i + 1]!, ring![(i + 2) % ring!.length]!, ring![(i + 3) % ring!.length]!]
      look(a, b)
      look((a + c) / 2, (b + d) / 2)
    }
  }
  const lift = Math.max(low, high - Math.min(DUG.most, DUG.share * height))
  return { lift, skirt: lift - low + UNDER }
}
