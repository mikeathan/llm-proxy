import type { OutlookHour, WeatherArtParts, WeatherColumn } from '../../types/weather'
import { clockOf, degrees } from './outlook'
import { weatherWord } from '../../constants/weatherOutlook'
import { ART, COLUMN_MIN_WIDTH, HORIZON, RAIN_SHOWN_FROM } from '../../constants/weatherArt'

// Which lines the weather art is made of, and which hours the strip shows. Pure, so the picture is tested as numbers; components/weather/ only paints it.

const SKY_SHOWS: ReadonlySet<string> = new Set(['clear', 'partly_cloudy', 'showers'])
const OVERCAST: ReadonlySet<string> = new Set(['cloudy', 'rain', 'drizzle', 'snow', 'thunderstorm', 'fog'])

/** More drops for a likelier shower; a chance nobody gave draws the middle amount. */
function rainPath(x: number, chance: number | undefined): string {
  const offsets = chance === undefined ? ART.drops.some : chance >= ART.heavyFrom ? ART.drops.many : chance >= ART.likelyFrom ? ART.drops.some : ART.drops.few
  return offsets.map((dx, i) => `M${x + dx} ${i % 2 ? 92 : 86}l-6 14`).join('')
}

/** The parts of one condition's drawing. An unknown condition gets the horizon alone, never a sun. */
export function artParts(condition: string, night: boolean, rain?: number): WeatherArtParts {
  const parts: WeatherArtParts = {}
  const sky = SKY_SHOWS.has(condition)
  const alone = condition === 'clear'
  if (sky) {
    const at = alone ? ART.alone : night ? ART.moonAside : condition === 'partly_cloudy' ? ART.sunHigh : ART.sunAside
    parts[night ? 'moon' : 'sun'] = at
    parts.stars = night
  }
  if (!sky && !OVERCAST.has(condition)) return parts
  if (alone) return parts
  const cloud = condition === 'partly_cloudy' ? ART.cloudLow : sky ? ART.cloudAside : ART.cloud
  parts.cloud = cloud
  if (!sky) parts.behind = ART.cloudBehind
  if (condition === 'rain' || condition === 'showers') parts.rain = rainPath(cloud.x, rain)
  if (condition === 'drizzle') parts.rain = ART.drizzle
  if (condition === 'snow') parts.snow = ART.snow
  if (condition === 'thunderstorm') parts.bolt = ART.bolt
  if (condition === 'fog') parts.fog = ART.fog
  return parts
}

/** The hours the strip has room for: all of them, or every second (third…) one. A weather word is written only where it changes. */
export function hourColumns(hours: readonly OutlookHour[], width: number): WeatherColumn[] {
  const every = Math.max(1, Math.ceil(hours.length / Math.max(1, Math.floor(width / COLUMN_MIN_WIDTH))))
  const shown = hours.filter((_, i) => i % every === 0)
  return shown.map((h, i) => ({
    time: h.time, condition: h.condition, night: h.night, rain: h.rain,
    clock: clockOf(h.time), temperature: degrees(h.temperature),
    word: i > 0 && shown[i - 1]!.condition === h.condition ? '' : weatherWord(h.condition),
    chance: h.rain !== undefined && h.rain >= RAIN_SHOWN_FROM ? `${Math.round(h.rain)}%` : '',
  }))
}

const round = (v: number): number => Math.round(v * 100) / 100

/**
 * The hills under the hours: two shapes taking turns across the width. Each is 240 units wide, ends at the height it began, and leaves and arrives on the
 * same slope, so any two join without a corner.
 */
export function horizonPath(width: number): string {
  const count = Math.max(1, Math.round(width / HORIZON.shapeWidth))
  const k = width / count / 240
  const scaled = (shape: string): string => shape.replace(/(-?\d+) (-?\d+)/g, (_, x: string, y: string) => `${round(Number(x) * k)} ${y}`)
  return `M0 ${HORIZON.base}${Array.from({ length: count }, (_, i) => scaled(HORIZON.hills[i % HORIZON.hills.length]!)).join('')}`
}
