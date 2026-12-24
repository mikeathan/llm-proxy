import type { AccentChoice, AccentId, Channels, ResolvedTokens, ThemeTokens, TokenName } from '../types/theme'
import { contrastRatio, formatChannels, mixChannels, parseColour } from './colour'

// An accent over any preset (plan frontend-redesign-v2, Phase 1b): the brand colour of
// the logo, the current-page marker, focus and the primary button's offset. A swatch
// is a starting colour, not a promise: it is moved toward white (dark presets) or
// black (light ones) until it reads on every surface and the preset's label colour
// reads on it, so no preset × accent pair can fail the contrast gate. A blended accent
// has a second colour the marks run into. Only the tokens that carry the accent are overridden; run state keeps its own colours.

export const ACCENTS: Readonly<Record<AccentId, { label: string; rgb: Channels; blend?: Channels }>> = {
  persimmon: { label: 'Persimmon', rgb: [255, 106, 61] },
  raspberry: { label: 'Raspberry', rgb: [240, 98, 146] },
  orchid: { label: 'Orchid', rgb: [210, 120, 235] },
  violet: { label: 'Violet', rgb: [170, 140, 255] },
  indigo: { label: 'Indigo', rgb: [120, 130, 255] },
  sky: { label: 'Sky', rgb: [96, 178, 240] },
  teal: { label: 'Teal', rgb: [44, 190, 196] },
  mint: { label: 'Mint', rgb: [72, 214, 160] },
  sand: { label: 'Sand', rgb: [226, 178, 112] },
  sunset: { label: 'Sunset', rgb: [255, 122, 80], blend: [236, 92, 168] },
  berry: { label: 'Berry', rgb: [238, 104, 160], blend: [150, 120, 255] },
  ocean: { label: 'Ocean', rgb: [90, 170, 255], blend: [50, 210, 190] },
  meadow: { label: 'Meadow', rgb: [110, 205, 120], blend: [235, 200, 80] },
}

/** Every background a colour must read on. */
export const SURFACES: readonly TokenName[] = ['canvas', 'surface', 'surface-raised', 'surface-hover', 'surface-local', 'surface-cloud', 'wash-1', 'wash-2']
const BODY_TEXT_MIN = 4.5
/** What a mark that is not text needs against its background. */
export const GRAPHIC_MIN = 3
const STEP = 0.05
const MAX_STEPS = 40
const BLACK: Channels = [0, 0, 0]
const WHITE: Channels = [255, 255, 255]

/** The colour a choice stands for; null for a custom colour that does not parse. */
export function accentChannels(choice: AccentChoice): Channels | null {
  return choice.kind === 'named' ? ACCENTS[choice.id].rgb : parseColour(choice.hex)
}

/** The second colour of a choice; undefined when it has only one. */
export function accentBlend(choice: AccentChoice): Channels | undefined {
  return choice.kind === 'named' ? ACCENTS[choice.id].blend : undefined
}

function channelsOf(tokens: ResolvedTokens, name: TokenName): Channels {
  const rgb = parseColour(tokens[name])
  if (!rgb) throw new Error(`--${name} is not an opaque colour: "${tokens[name]}"`)
  return rgb
}

/** `from` moved toward white on a dark canvas, or black on a light one, until it is `ok`. */
export function adjustOn(canvas: Channels, from: Channels, ok: (colour: Channels) => boolean): Channels {
  const toward = contrastRatio(canvas, WHITE) > contrastRatio(canvas, BLACK) ? WHITE : BLACK
  let colour = from
  for (let step = 0; step < MAX_STEPS && !ok(colour); step++) colour = mixChannels(colour, toward, STEP)
  return colour
}

/** The token overrides that put `base` (running into `blend`) on a preset, adjusted until the preset's pairs hold. */
export function accentOverrides(tokens: ResolvedTokens, base: Channels, blend?: Channels): ThemeTokens {
  const surfaces = SURFACES.map((name) => channelsOf(tokens, name))
  const label = channelsOf(tokens, 'text-on-accent')
  const canvas = channelsOf(tokens, 'canvas')
  const clears = (colour: Channels, min: number) => surfaces.every((surface) => contrastRatio(colour, surface) >= min)
  const adjust = (from: Channels, ok: (colour: Channels) => boolean) => formatChannels(adjustOn(canvas, from, ok))

  const holdsLabel = (colour: Channels) => contrastRatio(label, colour) >= BODY_TEXT_MIN
  const value = adjust(base, (c) => clears(c, BODY_TEXT_MIN) && holdsLabel(c))
  return { 'accent-brand': value, 'accent-blend': blend ? adjust(blend, (c) => clears(c, GRAPHIC_MIN) && holdsLabel(c)) : value, 'focus-ring': value }
}
