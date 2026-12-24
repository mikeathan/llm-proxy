import type { OutlookDay, OutlookHour, SkyScene } from '../../types/weather'
import { clockOf, degrees } from './outlook'

// Where everything in the sky drawing goes. Pure, so the picture is tested as numbers; components/weather/WeatherSky.vue only paints it.

/** The drawing's fixed heights, in pixels: the sky, then the temperature line and rain bars, then the hours. */
export const SKY = { height: 116, ground: 98, lineTop: 142, lineBottom: 172, barBase: 206, barMax: 26, hours: 222, total: 230 } as const
const CLOUDY: Record<string, { count: number; scale: number; heavy: boolean }> = {
  partly_cloudy: { count: 1, scale: 0.42, heavy: false },
  showers: { count: 1, scale: 0.55, heavy: true },
  drizzle: { count: 1, scale: 0.6, heavy: false },
  cloudy: { count: 1, scale: 0.68, heavy: false },
  fog: { count: 1, scale: 0.5, heavy: false },
  snow: { count: 1, scale: 0.68, heavy: false },
  rain: { count: 1, scale: 0.75, heavy: true },
  thunderstorm: { count: 1, scale: 0.8, heavy: true },
}
const DROPS: Record<string, number> = { drizzle: 2, showers: 3, rain: 4, thunderstorm: 4 }
const CLEAR = new Set(['clear', 'partly_cloudy', 'showers'])
const HOUR_MS = 3_600_000
/** Narrower than this a slot has no room for "07:00". */
const FULL_CLOCK_STEP = 44
// A fixed scatter, so the same hours always draw the same sky.
const jitter = (n: number): number => ((n * 7919) % 97) / 97

export function skyScene(hours: readonly OutlookHour[], days: readonly OutlookDay[], width: number): SkyScene {
  const n = Math.max(hours.length, 1)
  const step = width / n
  const mid = (i: number): number => round(step * i + step / 2)
  const scale = Math.min(Math.max(step / 62, 0.55), 1.15)
  return {
    width, step,
    stops: lightStops(hours),
    stars: hours.flatMap((h, i) => (h.night && CLEAR.has(h.condition) ? [0, 1, 2].map((k) => ({ x: round(step * i + step * jitter(i * 3 + k + 1)), y: round(10 + 58 * jitter(i * 5 + k * 11 + 2)) })) : [])),
    ...sunOf(hours, days, width),
    moon: moonOf(hours, mid),
    clouds: hours.flatMap((h, i) => {
      const c = CLOUDY[h.condition]
      return c ? [{ x: mid(i), y: round(38 + 12 * jitter(i + 4)), scale: round(c.scale * scale), heavy: c.heavy }] : []
    }),
    drops: hours.flatMap((h, i) => scatter(DROPS[h.condition] ?? 0, i, step, 62)),
    flakes: hours.flatMap((h, i) => scatter(h.condition === 'snow' ? 3 : 0, i, step, 64)),
    fog: hours.flatMap((h, i) => (h.condition === 'fog' ? [{ x: round(step * i), width: round(step) }] : [])),
    bolts: hours.flatMap((h, i) => (h.condition === 'thunderstorm' ? [{ x: mid(i) }] : [])),
    ...temperatures(hours, mid),
    bars: hours.flatMap((h, i) => (h.rain ? [{ x: round(mid(i) - step * 0.3), width: round(step * 0.6), height: round((Math.min(h.rain, 100) / 100) * SKY.barMax), label: h.rain >= 20 ? `${Math.round(h.rain)}%` : '' }] : [])),
    hours: hours.map((h, i) => ({ x: mid(i), label: step >= FULL_CLOCK_STEP ? clockOf(h.time) : clockOf(h.time).split(':')[0]! })),
  }
}

const round = (v: number): number => Math.round(v * 10) / 10

function scatter(count: number, i: number, step: number, top: number): { x: number; y: number }[] {
  return Array.from({ length: count }, (_, k) => ({ x: round(step * i + (step * (k + 0.7)) / (count + 0.4)), y: top + (k % 2) * 9 }))
}

/** Night, day, and a warm edge at each change between them. */
function lightStops(hours: readonly OutlookHour[]): SkyScene['stops'] {
  const n = hours.length
  const stops: SkyScene['stops'] = []
  hours.forEach((h, i) => {
    const light = h.night ? 'night' : 'day'
    if (i > 0 && hours[i - 1]!.night !== h.night) stops.push({ offset: round(i / n * 100) / 100, light: 'edge' })
    stops.push({ offset: round((i + 0.5) / n * 100) / 100, light })
  })
  return stops
}

/** The sun on its arc between sunrise and sunset, at the first sunny hour of the drawing; nothing when no hour shows it or the times are not known. */
function sunOf(hours: readonly OutlookHour[], days: readonly OutlookDay[], width: number): Pick<SkyScene, 'sun' | 'arc'> {
  const at = hours.findIndex((h) => !h.night && CLEAR.has(h.condition))
  if (at < 0) return {}
  const start = Date.parse(hours[0]!.time)
  const x = (t: number): number => ((t - start) / (hours.length * HOUR_MS)) * width
  const seen = Date.parse(hours[at]!.time) + HOUR_MS / 2
  const day = days.find((d) => d.sunrise && d.sunset && Date.parse(d.sunrise) <= seen && seen <= Date.parse(d.sunset))
  if (!day) return { sun: { x: round(x(seen)), y: 34 } }
  const [rise, set] = [Date.parse(day.sunrise!), Date.parse(day.sunset!)]
  const height = (t: number): number => SKY.ground - 72 * Math.sin((Math.PI * (t - rise)) / (set - rise))
  const path = Array.from({ length: 25 }, (_, k) => rise + ((set - rise) * k) / 24).map((t, k) => `${k ? 'L' : 'M'}${round(x(t))} ${round(height(t))}`).join('')
  return { sun: { x: round(x(seen)), y: round(height(seen)) }, arc: path }
}

function moonOf(hours: readonly OutlookHour[], mid: (i: number) => number): SkyScene['moon'] {
  const dark = hours.flatMap((h, i) => (h.night && CLEAR.has(h.condition) ? [i] : []))
  const clear = dark.filter((i) => hours[i]!.condition === 'clear') // over open sky when there is any, not behind a cloud
  const over = clear.length ? clear : dark
  return over.length ? { x: mid(over[Math.floor(over.length / 2)]!), y: 28 } : undefined
}

function temperatures(hours: readonly OutlookHour[], mid: (i: number) => number): Pick<SkyScene, 'line' | 'points'> {
  const temps = hours.flatMap((h) => (h.temperature === undefined ? [] : [h.temperature]))
  const [low, high] = [Math.min(...temps), Math.max(...temps)]
  // A flat day stays flat: the scale never stretches less than six degrees over the whole height.
  const span = Math.max(high - low, 6)
  const y = (t: number): number => round(SKY.lineBottom - ((t - low) / span) * (SKY.lineBottom - SKY.lineTop))
  let pen = false
  let line = ''
  const points: SkyScene['points'] = []
  hours.forEach((h, i) => {
    if (h.temperature === undefined) return void (pen = false)
    line += `${pen ? 'L' : 'M'}${mid(i)} ${y(h.temperature)}`
    pen = true
    points.push({ x: mid(i), y: y(h.temperature), label: degrees(h.temperature) })
  })
  return { line, points }
}
