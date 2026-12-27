/** One hour as every weather view draws it: a value the service did not give is absent, never zero. */
export interface OutlookHour {
  time: string
  condition: string
  temperature?: number
  feelsLike?: number
  rain?: number
  wind?: number
  night: boolean
}

export interface OutlookDay {
  date: string
  condition: string
  high?: number
  low?: number
  rain?: number
  sunrise?: string
  sunset?: string
}

/** A run of hours as clock moments: `from` is its first hour, `to` the end of its last. */
export interface HourSpan {
  from: string
  to: string
}

/** One named fact under the drawing. */
export interface WeatherFact {
  key: string
  label: string
  value: string
  note?: string
}

/** Where one shape of the weather art goes in its box. */
export interface ArtPlace {
  x: number
  y: number
  scale: number
}

/** The shapes one condition is drawn with; an absent one is not drawn. */
export interface WeatherArtParts {
  sun?: ArtPlace
  moon?: ArtPlace
  stars?: boolean
  cloud?: ArtPlace
  behind?: ArtPlace
  rain?: string
  snow?: string
  bolt?: string
  fog?: string
}

/** One hour of the strip, its words ready: empty where there is nothing to write. */
export interface WeatherColumn {
  time: string
  condition: string
  night: boolean
  rain?: number
  clock: string
  temperature: string
  word: string
  chance: string
}
