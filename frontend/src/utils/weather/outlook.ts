import type { BriefWeather } from '../../types/newsroom'
import type { WeatherReading } from '../../types/admin'
import type { HourSpan, OutlookDay, OutlookHour, WeatherFact } from '../../types/weather'
import { WEATHER_FACTS, WET_CHANCE, WET_CONDITIONS, outlookWords, weatherWord } from '../../constants/weatherOutlook'

const HOUR_MS = 3_600_000
const known = (has: boolean | undefined, v: number | undefined): number | undefined => (has ? (v ?? 0) : undefined)

/** Further than this from a day's solar noon, that day's sun times say nothing about an hour. */
const NEAR_NOON_MS = 18 * HOUR_MS

/**
 * Whether the middle of an hour is dark: before the sunrise or after the sunset of the nearest day that has both. Only where no day is near does the service's
 * own word decide; the Met Office gives that word for clear and partly cloudy hours only, so on its own a rainy night is drawn as day.
 */
function darkAt(time: string, days: readonly OutlookDay[], said: boolean): boolean {
  const mid = Date.parse(time) + HOUR_MS / 2
  let nearest: { off: number; dark: boolean } | undefined
  for (const d of days) {
    if (!d.sunrise || !d.sunset) continue
    const [rise, set] = [Date.parse(d.sunrise), Date.parse(d.sunset)]
    const off = Math.abs(mid - (rise + set) / 2)
    if (off <= NEAR_NOON_MS && (!nearest || off < nearest.off)) nearest = { off, dark: mid < rise || mid > set }
  }
  return nearest ? nearest.dark : said
}

/** The hours and days of a written brief, whose values carry a flag for "known". */
export function outlookOfBrief(view: NonNullable<BriefWeather['view']>): { hours: OutlookHour[]; days: OutlookDay[] } {
  const days = (view.days ?? []).map((d) => ({
    date: d.date, condition: d.condition, high: known(d.has_high, d.high), low: known(d.has_low, d.low), rain: known(d.has_rain_chance, d.rain_chance), sunrise: d.sunrise, sunset: d.sunset,
  }))
  return {
    hours: view.hours.map((h) => ({
      time: h.time, condition: h.condition, night: darkAt(h.time, days, h.night === true), temperature: known(h.has_temperature, h.temperature), feelsLike: known(h.has_feels_like, h.feels_like),
      rain: known(h.has_rain_chance, h.rain_chance), wind: known(h.has_wind, h.wind_kmh),
    })),
    days,
  }
}

/** The same for the live reading, which leaves an unknown value out. */
export function outlookOfReading(r: WeatherReading): { hours: OutlookHour[]; days: OutlookDay[] } {
  const days = (r.days ?? []).map((d) => ({ date: d.date, condition: d.condition, high: d.high, low: d.low, rain: d.rain_chance, sunrise: d.sunrise, sunset: d.sunset }))
  return {
    hours: (r.hours ?? []).map((h) => ({ time: h.time, condition: h.condition, night: darkAt(h.time, days, h.night === true), temperature: h.temperature, feelsLike: h.feels_like, rain: h.rain_chance, wind: h.wind_kmh })),
    days,
  }
}

export const clockOf = (iso: string): string => new Date(iso).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
export const degrees = (v: number | undefined): string => (v === undefined ? '' : `${Math.round(v) || 0}°`)
export const weekdayShort = (date: string): string => new Date(`${date}T12:00:00`).toLocaleDateString(undefined, { weekday: 'short' })

/** An hour is wet when rain is likely; without a chance the condition decides. */
export const isWet = (h: OutlookHour): boolean => (h.rain !== undefined ? h.rain >= WET_CHANCE : WET_CONDITIONS.has(h.condition))
const unknown = (h: OutlookHour): boolean => h.rain === undefined && h.condition === 'unknown'

/** The runs of hours for which `test` holds, in order. */
export function spans(hours: readonly OutlookHour[], test: (h: OutlookHour) => boolean): HourSpan[] {
  const out: HourSpan[] = []
  let from: string | null = null
  hours.forEach((h, i) => {
    if (!test(h)) return void (from = null)
    const to = new Date(Date.parse(h.time) + HOUR_MS).toISOString()
    if (from !== null && Date.parse(hours[i - 1]!.time) + HOUR_MS === Date.parse(h.time)) out[out.length - 1]!.to = to
    else out.push({ from: (from = h.time), to })
  })
  return out
}

const lengthOf = (s: HourSpan): number => Date.parse(s.to) - Date.parse(s.from)
const longest = (all: HourSpan[]): HourSpan | undefined => all.reduce<HourSpan | undefined>((best, s) => (!best || lengthOf(s) > lengthOf(best) ? s : best), undefined)

/** The hours ahead in one sentence, by rule and never by a model: when it is wet, or that it stays dry. Empty when nothing is known. */
export function outlookSentence(hours: readonly OutlookHour[]): string {
  if (!hours.length || hours.every(unknown)) return ''
  const snow = hours.some((h) => h.condition === 'snow' && isWet(h))
  const wet = spans(hours, isWet)
  if (!wet.length) return outlookWords.dry(clockOf(new Date(Date.parse(hours[hours.length - 1]!.time) + HOUR_MS).toISOString()), weatherWord(mostCommon(hours)))
  const what = snow ? outlookWords.snow : outlookWords.rain
  const first = wet[0]!
  const startsWet = first.from === hours[0]!.time
  const endsWet = wet[wet.length - 1]!.to === new Date(Date.parse(hours[hours.length - 1]!.time) + HOUR_MS).toISOString()
  if (wet.length > 1) return outlookWords.onAndOff(what, clockOf(first.from), clockOf(wet[wet.length - 1]!.to))
  if (startsWet && endsWet) return outlookWords.allWet(what)
  if (startsWet) return outlookWords.until(what, clockOf(first.to))
  if (endsWet) return outlookWords.from(what, clockOf(first.from))
  return outlookWords.between(what, clockOf(first.from), clockOf(first.to))
}

function mostCommon(hours: readonly OutlookHour[]): string {
  const seen = new Map<string, number>()
  for (const h of hours) seen.set(h.condition, (seen.get(h.condition) ?? 0) + 1)
  return [...seen].reduce((a, b) => (b[1] > a[1] ? b : a))[0]
}

const extreme = (hours: readonly OutlookHour[], pick: (h: OutlookHour) => number | undefined, better: (a: number, b: number) => boolean): OutlookHour | undefined =>
  hours.reduce<OutlookHour | undefined>((best, h) => {
    const [v, b] = [pick(h), best && pick(best)]
    return v !== undefined && (b === undefined || better(v, b)) ? h : best
  }, undefined)

/** A feels-like worth saying is this many degrees under the real one. */
const FEELS_GAP = 3
const MIN_DRY_HOURS = 2

/** The next moment of one kind (sunrise or sunset) among the days, seen from `now`. */
const nextSun = (days: readonly OutlookDay[], which: 'sunrise' | 'sunset', now: string): string | undefined =>
  days.map((d) => d[which]).find((t): t is string => t !== undefined && Date.parse(t) > Date.parse(now)) ?? days[0]?.[which]

/** The facts under the drawing, each only when the service gave what it needs. */
export function weatherFacts(hours: readonly OutlookHour[], days: readonly OutlookDay[]): WeatherFact[] {
  if (!hours.length) return []
  const now = hours[0]!.time
  const out: WeatherFact[] = []
  const coldest = extreme(hours, (h) => (h.feelsLike !== undefined && h.temperature !== undefined && h.temperature - h.feelsLike >= FEELS_GAP ? h.feelsLike : undefined), (a, b) => a < b)
  if (coldest) out.push({ key: 'feels', label: WEATHER_FACTS.feels, value: degrees(coldest.feelsLike), note: WEATHER_FACTS.at(clockOf(coldest.time)) })
  const wettest = extreme(hours, (h) => h.rain, (a, b) => a > b)
  if (wettest && (wettest.rain ?? 0) >= WET_CHANCE) {
    const dry = longest(spans(hours, (h) => !isWet(h) && !unknown(h) && !h.night)) // a dry window is for going out, so it is looked for in daylight
    if (dry && lengthOf(dry) >= MIN_DRY_HOURS * HOUR_MS) out.push({ key: 'dry', label: WEATHER_FACTS.dry, value: `${clockOf(dry.from)}–${clockOf(dry.to)}` })
  }
  const windy = extreme(hours, (h) => h.wind, (a, b) => a > b)
  if (windy) out.push({ key: 'wind', label: WEATHER_FACTS.wind, value: `${Math.round(windy.wind ?? 0)} km/h`, note: WEATHER_FACTS.at(clockOf(windy.time)) })
  const [rise, set] = [nextSun(days, 'sunrise', now), nextSun(days, 'sunset', now)]
  if (rise) out.push({ key: 'sunrise', label: WEATHER_FACTS.sunrise, value: clockOf(rise) })
  if (set) out.push({ key: 'sunset', label: WEATHER_FACTS.sunset, value: clockOf(set) })
  return out
}

/** Today's high and low when the service gave them, else those of the hours ahead. */
export function highLow(hours: readonly OutlookHour[], days: readonly OutlookDay[]): string {
  const temps = hours.flatMap((h) => (h.temperature === undefined ? [] : [h.temperature]))
  const high = days[0]?.high ?? (temps.length ? Math.max(...temps) : undefined)
  const low = days[0]?.low ?? (temps.length ? Math.min(...temps) : undefined)
  return high === undefined || low === undefined ? '' : WEATHER_FACTS.highLow(degrees(high), degrees(low))
}
