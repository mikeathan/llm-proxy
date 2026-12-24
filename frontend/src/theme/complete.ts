import type { Channels, PresetId, ThemeTokens, TokenName } from '../types/theme'
import { GRAPHIC_MIN, SURFACES, adjustOn } from './accent'
import { contrastRatio, formatChannels, mixChannels, parseColour } from './colour'
import { PRESETS } from './presets'

// A custom theme says only what differs from its preset. Some tokens follow from others: a new page colour under the preset's own wash, or a
// new brand colour blending into the preset's old one, would mix two themes. What the theme did not say is worked out from what it did.

const TINT = 0.1
const CHART_COLOURS: readonly TokenName[] = ['data-1', 'data-2', 'data-3', 'data-4', 'data-5', 'data-6', 'data-7', 'data-8']
const LOCAL_HUE: Channels = [110, 205, 180]
const CLOUD_HUE: Channels = [150, 165, 255]

export function completeOverrides(base: PresetId, overrides: ThemeTokens): ThemeTokens {
  const out: ThemeTokens = { ...overrides }
  const fill = (name: TokenName, value: string) => {
    if (overrides[name] === undefined) out[name] = value
  }
  if (overrides['accent-brand']) fill('accent-blend', overrides['accent-brand'])
  if (overrides.canvas) {
    fill('wash-1', overrides.canvas)
    fill('wash-2', overrides.canvas)
  }
  const surface = overrides.canvas || overrides.surface ? parseColour(overrides.surface ?? PRESETS[base].tokens.surface) : null
  if (surface) {
    fill('surface-local', formatChannels(mixChannels(surface, LOCAL_HUE, TINT)))
    fill('surface-cloud', formatChannels(mixChannels(surface, CLOUD_HUE, TINT)))
  }
  // The editor does not offer the chart colours, so on other backgrounds they are moved until they read there.
  if (SURFACES.some((name) => overrides[name] !== undefined)) {
    const colourOf = (name: TokenName) => parseColour(out[name] ?? PRESETS[base].tokens[name])
    const backgrounds = SURFACES.map(colourOf).filter((c) => c !== null)
    const canvas = colourOf('canvas')
    for (const name of CHART_COLOURS) {
      const colour = colourOf(name)
      if (canvas && colour) fill(name, formatChannels(adjustOn(canvas, colour, (c) => backgrounds.every((b) => contrastRatio(c, b) >= GRAPHIC_MIN))))
    }
  }
  return out
}
