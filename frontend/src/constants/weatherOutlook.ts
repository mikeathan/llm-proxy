import { weatherConditionWord } from './weather'

// The words and thresholds of the drawn weather (the brief's weather box and the Weather card).

/** From this chance of rain an hour counts as wet. */
export const WET_CHANCE = 40
export const WET_CONDITIONS: ReadonlySet<string> = new Set(['drizzle', 'rain', 'showers', 'snow', 'thunderstorm'])
export const weatherWord = weatherConditionWord

export const outlookWords = {
  rain: 'Rain',
  snow: 'Snow',
  dry: (until: string, sky: string): string => `Dry until ${until}, mostly ${sky.toLowerCase()}.`,
  allWet: (what: string): string => `${what} likely in every hour ahead.`,
  until: (what: string, to: string): string => `${what} until ${to}, then dry.`,
  from: (what: string, from: string): string => `Dry until ${from}, then ${what.toLowerCase()}.`,
  between: (what: string, from: string, to: string): string => `${what} from ${from} to ${to}, dry before and after.`,
  onAndOff: (what: string, from: string, to: string): string => `${what} on and off from ${from} to ${to}.`,
} as const

export const WEATHER_FACTS = {
  feels: 'Feels like',
  dry: 'Best dry window',
  wind: 'Strongest wind',
  sunrise: 'Sunrise',
  sunset: 'Sunset',
  at: (clock: string): string => `at ${clock}`,
  highLow: (high: string, low: string): string => `High ${high}, low ${low}`,
} as const
export const WEATHER_DAYS_LABEL = 'The days after'
export const WEATHER_WARNING_LABEL = 'Weather warning'
export const WEATHER_HOURS_TABLE = 'The weather by the hour'
export const skyLabel = (from: string, to: string, sentence: string): string => `The sky from ${from} to ${to}. ${sentence}`.trim()
