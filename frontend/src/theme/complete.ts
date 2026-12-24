import type { Channels, PresetId, ThemeTokens, TokenName } from '../types/theme'
import { formatChannels, mixChannels, parseColour } from './colour'
import { PRESETS } from './presets'

// A custom theme says only what differs from its preset. Some tokens follow from others: a new page colour under the preset's own wash, or a
// new brand colour blending into the preset's old one, would mix two themes. What the theme did not say is worked out from what it did.

const TINT = 0.12
const LOCAL_HUE: Channels = [232, 170, 60]
const CLOUD_HUE: Channels = [90, 120, 255]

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
  return out
}
