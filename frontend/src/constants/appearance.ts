import type { ThemeGroup, TokenName } from '../types/theme'
import type { ChoiceOption } from '../types/ui'

// The words of Settings · Appearance and its theme editor (SPEC-003 §7).

/** The built-in groups, then the owner's own themes. */
export const OWN_GROUP = 'yours'
export const THEME_GROUP_LABELS: Readonly<Record<ThemeGroup, string>> = { dark: 'Dark', light: 'Light', blended: 'Blended' }
export const OWN_GROUP_LABEL = 'Yours'
export const THEME_GROUPS_LABEL = 'Kind of theme'

export const COPY_THEME = 'Copy this theme'
export const COPY_THEME_HINT = 'Copy it to change its colours'
export const CHANGE_COLOURS = 'Change its colours'
export const IMPORT_THEME = 'Import'
export const SURPRISE_ME = 'Surprise me'
export const FOLLOW_SYSTEM = 'Follow the system light and dark'
export const NO_OWN_THEMES = 'No themes of your own yet. Copy the one in use and change it, or import a theme file.'
export const OWN_THEMES_KEPT = 'Your themes are kept in this browser only. Export one to keep a copy.'
export const OWN_ACCENT_NOTE = 'Your own theme sets its own accent. Pick a built-in theme to choose one here.'
export const THEME_ACTIONS = (label: string): string => `Actions for ${label}`

/** What the sample of the app shows. Not real data. */
export const SAMPLE = {
  headline: 'Good morning. Two things need a look.',
  line: 'Rain from 10:00. The backup finished at 03:12.',
  tags: [{ token: 'state-success', label: 'Done' }, { token: 'state-running', label: 'Running' }, { token: 'state-error', label: 'Failed' }],
  field: 'Ask anything',
  button: 'Send',
} as const satisfies { tags: readonly { token: TokenName; label: string }[]; [key: string]: unknown }

/** An editable token in plain words; a name missing here shows as its code name. */
export const TOKEN_LABELS: Readonly<Partial<Record<TokenName, string>>> = {
  canvas: 'Page',
  surface: 'Fields and menus',
  'surface-raised': 'Panels',
  'surface-hover': 'Under the pointer',
  'surface-active': 'Chosen item',
  'surface-local': 'Runs on this computer',
  'surface-cloud': 'Runs in a cloud',
  'wash-1': 'Blend, top left',
  'wash-2': 'Blend, bottom right',
  'border-hairline': 'Thin lines',
  'border-strong': 'Strong lines',
  'border-control': 'Edges of fields and buttons',
  'text-primary': 'Text',
  'text-secondary': 'Second text',
  'text-muted': 'Quiet text',
  'text-faint': 'Quietest text',
  'text-decorative': 'Ornaments',
  'text-inverse': 'Text on a main button',
  'text-on-accent': 'Text on the accent',
  'accent-brand': 'Accent',
  'accent-blend': 'Second accent',
  'accent-info': 'Information',
  'accent-info-text': 'Links',
  'state-success': 'Done',
  'state-running': 'Running',
  'state-queued': 'Waiting',
  'state-error': 'Failed',
  'state-live': 'Live',
  'focus-ring': 'Keyboard focus',
  'bar-track': 'Empty part of a bar',
  scrim: 'Shade behind a sheet',
  'radius-sm': 'Small corners',
  'radius-md': 'Corners',
  'radius-lg': 'Large corners',
  'offset-control': 'Button print',
  'space-unit': 'Spacing',
  'motion-fast': 'Quick movement',
  'motion-base': 'Movement',
  'motion-slow': 'Slow movement',
}
export const tokenLabel = (name: TokenName): string => TOKEN_LABELS[name] ?? name

/** The editor's parts. `all` has every editable token, with its code name, as a theme file writes it. */
export const EDITOR_ALL = 'all'
export const EDITOR_PARTS: Readonly<Record<string, readonly TokenName[]>> = {
  main: ['canvas', 'surface-raised', 'text-primary', 'accent-brand', 'accent-blend', 'accent-info-text'],
  text: ['text-primary', 'text-secondary', 'text-muted', 'text-faint', 'text-inverse', 'text-on-accent'],
  status: ['state-success', 'state-running', 'state-queued', 'state-error', 'state-live', 'accent-info'],
  shape: ['radius-sm', 'radius-md', 'radius-lg', 'offset-control', 'space-unit', 'motion-fast', 'motion-base', 'motion-slow'],
}
export const EDITOR_PART_OPTIONS: ChoiceOption[] = [
  { value: 'main', label: 'Main' },
  { value: 'text', label: 'Text' },
  { value: 'status', label: 'Status' },
  { value: 'shape', label: 'Shape' },
  { value: EDITOR_ALL, label: 'All' },
]
export const EDITOR_PARTS_LABEL = 'Part of the theme'
