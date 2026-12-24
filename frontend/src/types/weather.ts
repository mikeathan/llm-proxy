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

export interface SkyCloud {
  x: number
  y: number
  scale: number
  heavy: boolean
}

/** Everything the sky drawing needs, already placed: x and y are pixels of the box it was planned for. */
export interface SkyScene {
  width: number
  step: number
  stops: { offset: number; light: 'night' | 'edge' | 'day' }[]
  stars: { x: number; y: number }[]
  sun?: { x: number; y: number }
  arc?: string
  moon?: { x: number; y: number }
  clouds: SkyCloud[]
  drops: { x: number; y: number }[]
  flakes: { x: number; y: number }[]
  fog: { x: number; width: number }[]
  bolts: { x: number }[]
  /** The temperature line, broken where a value is missing. */
  line: string
  points: { x: number; y: number; label: string }[]
  bars: { x: number; width: number; height: number; label: string }[]
  hours: { x: number; label: string }[]
}
