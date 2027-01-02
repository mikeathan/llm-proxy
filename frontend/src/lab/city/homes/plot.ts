// A plot of a made-up suburb (ADR-0230): no two fronts in one line, a wing or a garage beside some houses, and a drive to the street. All of it by the place of the
// plot alone: the numbers a city is made up from stay in their order, so that a saved one keeps its streets.

/** In metres: how far a front stands from the street at least and by how much more, how wide a house is at least; and how wide its drive is. */
const [FRONT, BACK_BY, LEAST] = [4.5, 6, 7.5]
export const DRIVE = 2.8
/** How many of a hundred have a wing behind, and how many a garage. */
const [WINGS, GARAGES] = [0.34, 0.3]
/** How many of the smaller cross streets of a suburb were never built, and of its streets: they end, or run on round a longer block. */
export const UNBUILT = { across: 0.5, along: 0.1 }

/** The same number from 0 to 1 for the same place each time. */
export const luck = (x: number, z: number, k: number) => { const v = Math.sin(x * 12.9898 + z * 78.233 + k * 37.719) * 43758.5453; return v - Math.floor(v) }

interface Plot { house: [number, number][]; garage: [number, number][] | null; drive: [number, number][] }

/** What stands on a plot so many metres wide, whose house is so deep: u along the street from the left side of the plot, v away from it. */
export function plotOf(wide: number, deep: number, of: (k: number) => number): Plot {
  const front = FRONT + BACK_BY * of(1) ** 1.5
  const garage = of(2) < GARAGES && wide > LEAST + 6
  const most = wide - 2.4 - (garage ? 3.6 : 0)
  const own = Math.max(Math.min(LEAST, most), most * (0.68 + 0.32 * of(3)))
  const left = 1.2 + (most - own) * of(4)
  const right = left + own
  const back = front + deep * (0.85 + 0.25 * of(5))
  const box = (a: number, b: number, c: number, d: number): [number, number][] => [[a, c], [b, c], [b, d], [a, d]]
  const wing = own * (0.42 + 0.14 * of(6))
  const reach = back + 2.5 + 3 * of(7)
  const house = of(8) < WINGS
    ? of(9) < 0.5 ? [[left, front], [right, front], [right, back], [left + wing, back], [left + wing, reach], [left, reach]] as [number, number][] : [[left, front], [right, front], [right, reach], [right - wing, reach], [right - wing, back], [left, back]] as [number, number][]
    : box(left, right, front, back)
  const at = garage ? right + 1.9 : left + 1.6
  return { house, garage: garage ? box(right + 0.3, right + 3.5, front + 1.5, front + 7) : null, drive: [[at, -3], [at, garage ? front + 1.5 : front]] }
}
