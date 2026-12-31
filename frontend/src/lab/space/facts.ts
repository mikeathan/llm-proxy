import type { LabWorldFacts, LabWorldName } from '../../types/lab/space'

// The worlds of our sun in numbers (NASA's planetary fact sheets, rounded): kilometres, million kilometres, days, hours and degrees.

const world = (name: string, [radius, distance, year, day, tilt, slope, oval, moons]: readonly [number, number, number, number, number, number, number, number]): LabWorldFacts => ({ name, radius, distance, year, day, tilt, slope, oval, moons })

export const FACTS: Record<LabWorldName, LabWorldFacts> = {
  mercury: world('Mercury', [2440, 57.9, 88, 1407.6, 0, 7, 0.206, 0]),
  venus: world('Venus', [6052, 108.2, 224.7, -5832.5, 2.6, 3.4, 0.007, 0]),
  earth: world('Earth', [6371, 149.6, 365.2, 23.9, 23.4, 0, 0.017, 1]),
  moon: world('Moon', [1737, 0.384, 27.3, 655.7, 6.7, 5.1, 0.055, 0]),
  mars: world('Mars', [3390, 228, 687, 24.6, 25.2, 1.8, 0.094, 2]),
  jupiter: world('Jupiter', [69911, 778.5, 4331, 9.9, 3.1, 1.3, 0.049, 95]),
  saturn: world('Saturn', [58232, 1432, 10747, 10.7, 26.7, 2.5, 0.052, 146]),
  uranus: world('Uranus', [25362, 2867, 30589, -17.2, 97.8, 0.8, 0.047, 28]),
  neptune: world('Neptune', [24622, 4515, 59800, 16.1, 28.3, 1.8, 0.01, 16]),
  pluto: world('Pluto', [1188, 5906.4, 90560, -153.3, 119.5, 17.2, 0.244, 5]),
}
