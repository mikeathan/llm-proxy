// The geometry of the weather art, in its own 240 by 120 box.

export const ART = {
  /** Where a sun or a moon stands: alone and large, or clear of the cloud's top right. */
  alone: { x: 120, y: 56, scale: 1.5 },
  sunAside: { x: 196, y: 36, scale: 1 },
  moonAside: { x: 196, y: 30, scale: 1 },
  sunHigh: { x: 186, y: 36, scale: 1 },
  cloud: { x: 120, y: 56, scale: 1 },
  cloudAside: { x: 108, y: 62, scale: 1 },
  cloudLow: { x: 104, y: 72, scale: 0.85 },
  cloudBehind: { x: 150, y: 42, scale: 0.66 },
  likelyFrom: 30,
  heavyFrom: 50,
  drops: { few: [-14, 18], some: [-24, 0, 24], many: [-32, -16, 0, 16, 32] },
  drizzle: 'M90 88l-2 5M106 94l-2 5M122 88l-2 5M138 94l-2 5M154 88l-2 5',
  snow: 'M88 88h8M92 84v8M118 94h8M122 90v8M146 88h8M150 84v8',
  bolt: 'M128 76l-10 18h12l-8 18',
  fog: 'M76 88h88M92 96h70M70 104h94',
} as const

export const ART_CLOUD = 'M-46 18h88a15 15 0 0 0 2-30 22 22 0 0 0-42-8 17 17 0 0 0-48 12 13 13 0 0 0 0 26z'
export const ART_MOON = 'M5 -13.1A14 14 0 1 0 12.9 5.4A11 11 0 0 1 5 -13.1z'
export const ART_SUN_RAYS = 'M20 0L28 0M14.1 14.1L19.8 19.8M0 20L0 28M-14.1 14.1L-19.8 19.8M-20 0L-28 0M-14.1 -14.1L-19.8 -19.8M0 -20L0 -28M14.1 -14.1L19.8 -19.8'
export const ART_STARS = 'M52 28v8M48 32h8M206 76v6M203 79h6M84 14v5M81.5 16.5h5'
export const ART_GROUND = 'M0 112c30-12 56-12 84-3s58 8 90-3 46-6 66 1'
/** The whole scene with its ground, and the tighter cut used for one hour. */
export const ART_VIEW = { scene: '0 0 240 120', hour: '40 0 192 112' } as const

/** Narrower than this a column has no room for "07:00". */
export const COLUMN_MIN_WIDTH = 52
/** A smaller chance of rain is not worth a number under an hour. */
export const RAIN_SHOWN_FROM = 20
/** Relative curves as pairs of "x y"; only x is stretched to the width. */
export const HORIZON = {
  shapeWidth: 320, base: 14, height: 24,
  hills: ['c30 -12 56 -12 84 -3s58 8 90 -3s46 14 66 6', 'c30 -12 60 0 92 -2s50 -12 78 -4s50 14 70 6'],
} as const
