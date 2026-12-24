import type { TokenName, TokenSpec } from '../types/theme'

// The one list of token names (plan: tokenRegistry). styles/tokens.css, the
// validator, the Tailwind map and the theme editor all derive from it; the
// Record type makes the compiler reject a TokenName without a spec.
const colour: TokenSpec = { kind: 'colour', scope: 'theme', editable: true }
// Set per theme, but not a choice of the editor: eight hues that must stay apart from each other.
const dataColour: TokenSpec = { kind: 'colour', scope: 'theme', editable: false }
// How solid a panel is over the page: 1, or less in a theme whose page blends two colours.
const themeNumber: TokenSpec = { kind: 'number', scope: 'theme', editable: false }
const length: TokenSpec = { kind: 'length', scope: 'global', editable: true }
const typeLength: TokenSpec = { kind: 'length', scope: 'global', editable: false }
const duration: TokenSpec = { kind: 'duration', scope: 'global', editable: true }
const font: TokenSpec = { kind: 'font', scope: 'global', editable: false }
const easing: TokenSpec = { kind: 'easing', scope: 'global', editable: false }
const number: TokenSpec = { kind: 'number', scope: 'global', editable: false }

export const TOKEN_REGISTRY: Readonly<Record<TokenName, TokenSpec>> = {
  canvas: colour,
  surface: colour,
  'surface-raised': colour,
  'surface-hover': colour,
  'surface-active': colour,
  'surface-local': colour,
  'surface-cloud': colour,
  'wash-1': colour,
  'wash-2': colour,
  'border-hairline': colour,
  'border-strong': colour,
  'border-control': colour,
  'text-primary': colour,
  'text-secondary': colour,
  'text-muted': colour,
  'text-faint': colour,
  'text-decorative': colour,
  'text-inverse': colour,
  'text-on-accent': colour,
  'accent-brand': colour,
  'accent-blend': colour,
  'accent-info': colour,
  'accent-info-text': colour,
  'state-success': colour,
  'state-running': colour,
  'state-queued': colour,
  'state-error': colour,
  'state-live': colour,
  'focus-ring': colour,
  'bar-track': colour,
  scrim: colour,
  'data-1': dataColour,
  'data-2': dataColour,
  'data-3': dataColour,
  'data-4': dataColour,
  'data-5': dataColour,
  'data-6': dataColour,
  'data-7': dataColour,
  'data-8': dataColour,
  'pane-alpha': themeNumber,
  'font-sans': font,
  'font-mono': font,
  'text-micro': typeLength,
  'tracking-micro': typeLength,
  'text-body': typeLength,
  'text-input-phone': typeLength,
  'text-small': typeLength,
  'text-heading': typeLength,
  'text-display': typeLength,
  'text-title': typeLength,
  'text-numeral': typeLength,
  'leading-body': number,
  'radius-sm': length,
  'radius-md': length,
  'radius-lg': length,
  'offset-control': length,
  'space-unit': length,
  'motion-fast': duration,
  'motion-base': duration,
  'motion-slow': duration,
  'ease-standard': easing,
  'ease-emphasised': easing,
}

export const TOKEN_NAMES = Object.keys(TOKEN_REGISTRY) as readonly TokenName[]

export function isTokenName(name: string): name is TokenName {
  return Object.prototype.hasOwnProperty.call(TOKEN_REGISTRY, name)
}
