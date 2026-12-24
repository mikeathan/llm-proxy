const KM = 1000
const TO_KM = 995
const STEP = 10

/** A distance as people say it: "240 m", "1.5 km". Under a kilometre it is rounded to ten metres, which is as exact as a map pin is. */
export function formatDistance(meters: number): string {
  if (meters < TO_KM) return `${Math.round(meters / STEP) * STEP} m`
  return `${(meters / KM).toFixed(1)} km`
}
