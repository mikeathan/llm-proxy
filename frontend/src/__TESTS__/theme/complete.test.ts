import { describe, expect, it } from 'vitest'
import { completeOverrides } from '../../theme/complete'
import { PRESETS } from '../../theme/presets'
import { TOKEN_REGISTRY } from '../../theme/tokenRegistry'
import { validateCustomTheme } from '../../theme/validate'

describe('completeOverrides', () => {
  it('leaves a theme that changes none of the leading colours alone', () => {
    expect(completeOverrides('aurora', { 'text-muted': '1 2 3' })).toEqual({ 'text-muted': '1 2 3' })
  })

  it('a new brand colour does not run into the preset’s old one', () => {
    expect(completeOverrides('aurora', { 'accent-brand': '9 9 9' })['accent-blend']).toBe('9 9 9')
  })

  it('a new page colour takes the preset’s wash and card tints with it', () => {
    const out = completeOverrides('aurora', { canvas: '20 20 20' })
    expect([out['wash-1'], out['wash-2']]).toEqual(['20 20 20', '20 20 20'])
    expect(out['surface-local']).toBeDefined()
    expect(out['surface-local']).not.toBe(PRESETS.aurora.tokens['surface-local'])
  })

  // The editor does not offer the chart colours, so their owner could not have fixed a pair that fails.
  it.each([
    ['retro-paper', 'retro-dark'],
    ['retro-dark', 'retro-paper'],
  ] as const)('the colours of %s over %s leave every chart colour readable', (from, base) => {
    const said = Object.entries(PRESETS[from].tokens).filter(([name]) => {
      const spec = TOKEN_REGISTRY[name as keyof typeof TOKEN_REGISTRY]
      return spec.kind === 'colour' && spec.editable
    })
    const result = validateCustomTheme({ id: 'mine', label: 'Mine', base, overrides: Object.fromEntries(said) })
    expect(result.ok && result.contrastFailures).toEqual([])
  })

  it('never replaces what the theme says itself', () => {
    const own = { canvas: '20 20 20', 'wash-1': '1 1 1', 'accent-brand': '9 9 9', 'accent-blend': '8 8 8' }
    expect(completeOverrides('aurora', own)).toMatchObject(own)
  })
})
