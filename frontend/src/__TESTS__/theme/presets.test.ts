import { describe, expect, it } from 'vitest'
import { BASE_PRESET_ID, DEFAULT_PRESET_ID, PRESETS } from '../../theme/presets'
import { PRESET_IDS } from '../../types/theme'
import { TOKEN_NAMES } from '../../theme/tokenRegistry'
import { evaluateContrast } from '../../theme/contrastPairs'
import { contrastRatio, mixChannels, parseColour } from '../../theme/colour'
import type { TokenName } from '../../types/theme'
import tokensCss from '../../styles/tokens.css?raw'

describe('presets (from styles/tokens.css)', () => {
  it('defaults to retro-dark and lists every preset', () => {
    expect(DEFAULT_PRESET_ID).toBe('retro-dark-soft')
    expect(BASE_PRESET_ID).toBe('retro-dark')
    expect(PRESET_IDS).toEqual([
      'retro-dark',
      'retro-dark-soft',
      'retro-dark-lifted',
      'retro-midnight',
      'retro-forest',
      'retro-plum',
      'retro-paper',
      'retro-paper-cool',
      'retro-sand',
      'slate',
      'aurora',
      'dusk',
      'ember',
      'abyss',
      'porcelain',
      'sage',
      'dawn',
      'lagoon',
      'blueprint',
      'phosphor',
      'hothouse',
      'claret',
      'fig',
      'neon',
      'riso',
      'butter',
      'pool',
    ])
  })

  it('registers every preset block in tokens.css, and every id has a block', () => {
    const blockIds = [...new Set([...tokensCss.matchAll(/\[data-theme='([a-z-]+)'\]/g)].map((m) => m[1]))]
    expect(blockIds.sort()).toEqual([...PRESET_IDS].sort())
  })

  it.each(PRESET_IDS)('%s defines every registered token', (id) => {
    expect(Object.keys(PRESETS[id].tokens).sort()).toEqual([...TOKEN_NAMES].sort())
  })

  it.each(PRESET_IDS)('%s stores every colour as an opaque channel triple', (id) => {
    const tokens = PRESETS[id].tokens
    expect(parseColour(tokens.canvas)).not.toBeNull()
    expect(parseColour(tokens['text-on-accent'])).not.toBeNull()
  })

  it.each(PRESET_IDS)('%s passes every contrast pair', (id) => {
    const failures = evaluateContrast(PRESETS[id].tokens).filter((r) => !r.pass)
    expect(failures).toEqual([])
  })

  // A panel of a blended theme is part panel and part page, so text must read on every mix of the two, not only on each.
  it.each(PRESET_IDS.filter((id) => PRESETS[id].group === 'blended'))('%s keeps text readable on a panel the page shows through', (id) => {
    const colour = (name: TokenName) => parseColour(PRESETS[id].tokens[name])!
    const solid = Number(PRESETS[id].tokens['pane-alpha'])
    expect(solid).toBeLessThan(1)
    for (const pane of ['surface-raised', 'surface-local', 'surface-cloud'] as const) for (const page of ['canvas', 'wash-1', 'wash-2'] as const) {
      const seen = mixChannels(colour(page), colour(pane), solid)
      for (const text of ['text-primary', 'text-secondary', 'text-muted', 'text-faint', 'accent-brand', 'state-error', 'state-success', 'accent-info-text'] as const) {
        expect(contrastRatio(colour(text), seen), `${text} on ${pane} over ${page}`).toBeGreaterThanOrEqual(4.5)
      }
    }
  })

  it('carries each preset scheme, and lifted inherits dark except what it lifts', () => {
    expect(PRESETS['retro-dark'].scheme).toBe('dark')
    expect(PRESETS['retro-paper'].scheme).toBe('light')
    expect(PRESETS['retro-dark-lifted'].tokens.canvas).not.toBe(PRESETS['retro-dark'].tokens.canvas)
    expect(PRESETS['retro-dark-lifted'].tokens['text-primary']).toBe(PRESETS['retro-dark'].tokens['text-primary'])
  })

  it('soft dark is a lighter, dark-scheme step above the ink, with the same cream text', () => {
    const [ink, soft, lifted] = [PRESETS['retro-dark'], PRESETS['retro-dark-soft'], PRESETS['retro-dark-lifted']]
    expect(soft.scheme).toBe('dark')
    expect(soft.label).toBe('Retro dark · soft')
    expect(soft.tokens.canvas).toBe('34 32 29')
    const lightness = (t: { canvas: string }) => t.canvas.split(' ').map(Number).reduce((a, b) => a + b, 0)
    expect(lightness(soft.tokens)).toBeGreaterThan(lightness(lifted.tokens))
    expect(lightness(lifted.tokens)).toBeGreaterThan(lightness(ink.tokens))
    expect(soft.tokens['text-primary']).toBe(ink.tokens['text-primary'])
  })
})
