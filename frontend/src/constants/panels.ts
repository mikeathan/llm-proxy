import type { SourceAuthKind } from '../types/panels'

// Words of the HTTP sources and panels sections on Agents · Tools (plan sources-and-panels).
export const SOURCES_TITLE = 'HTTP sources'
export const SOURCES_INTRO =
  'An address on your network or the internet that the assistant and your panels can read, such as a Pi-hole or a Home Assistant API. Each one becomes a tool that reads it without asking; the model cannot change the address or the request.'
export const SOURCES_OFF_TITLE = 'HTTP sources are switched off'
export const SOURCES_OFF_BODY = 'Saved sources are kept, but no chat or panel can read them until the module is on.'
export const SOURCE_ADD = 'Add a source'
export const SOURCE_SAVE_ADD = 'Add source'
export const SOURCE_SAVE_EDIT = 'Save'
export const SOURCE_TEST = 'Test'
export const SOURCE_CANCEL = 'Cancel'
export const SOURCE_REMOVE = 'Remove'
export const SOURCE_EDIT = 'Edit'
export const SOURCE_EMPTY = 'No sources yet.'
export const SOURCE_FIELD_NAME = 'Name'
export const SOURCE_FIELD_NAME_HINT = 'Lowercase letters, digits and dashes. The tool is called source__ and this name.'
export const SOURCE_FIELD_ABOUT = 'What it is'
export const SOURCE_FIELD_ABOUT_HINT = 'One line the assistant reads to know when to use it.'
export const SOURCE_FIELD_URL = 'Address'
export const SOURCE_FIELD_URL_HINT = 'Read with one GET. A key in the address is refused: put it in the sign-in below.'
export const SOURCE_AUTH_LABEL = 'Sign-in'
export const SOURCE_AUTH_LABELS: Record<SourceAuthKind, string> = { none: 'None', bearer: 'Bearer token', header: 'Named header' }
export const SOURCE_FIELD_HEADER = 'Header name'
export const SOURCE_FIELD_SECRET = 'Key'
export const SOURCE_SECRET_KEEP = 'Leave empty to keep the stored key.'
export const SOURCE_SECRET_NEW = 'Sealed on this computer; it never comes back to the screen.'
export const SOURCE_SECRET_HOST_CHANGED = 'The address or the sign-in changed, so the key must be typed again.'
export const SOURCE_FIELDS_LABEL = 'Values to pick out'
export const SOURCE_FIELDS_HINT = 'Optional. A path such as data.temp or items[0].name or items[*].name. With none, the whole answer is read.'
export const SOURCE_FIELD_ADD = 'Add a value'
export const SOURCE_TEST_OK = 'It answered.'
export const SOURCE_SAMPLE = 'What it answered'
export const sourceRemoveTitle = (name: string) => `Remove ${name}?`
export const SOURCE_REMOVE_MESSAGE = 'Chats and panels can no longer read it. A panel that reads it shows a problem until it is changed.'

export const PANELS_TITLE = 'Panels'
export const PANELS_INTRO =
  'Dashboard cards made from your tools and sources. Ask the assistant for one ("a panel with the TV power and today\'s energy"); it shows a draft you can preview and add.'
export const PANELS_EMPTY = 'No panels yet. Ask the assistant to build one.'
export const PANELS_OFF_TITLE = 'Panels are switched off'
export const PANELS_OFF_BODY = 'Saved panels are kept, but their cards show nothing until the module is on.'
export const panelRemoveTitle = (title: string) => `Remove the panel ${title}?`
export const PANEL_REMOVE_MESSAGE = 'Its card on the dashboard says it was removed until you take it off the board.'
export const panelPieceCount = (n: number) => (n === 1 ? '1 piece' : `${n} pieces`)
