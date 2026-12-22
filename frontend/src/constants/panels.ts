import type { DashboardCardSize, DashboardCols } from '../types/dashboard'
import type { PanelRefresh, PanelsLayout, SourceAuthKind, SourceCategory } from '../types/panels'

// Words of the HTTP sources and panels sections on Agents · Tools, and of a panel card (plans sources-and-panels, services-and-panel-fixes).
export const SOURCES_TITLE = 'Sources'
/** Long text on a card stops after this many characters until the owner presses Show all. */
export const PIECE_TEXT_CLAMP = 280
export const PIECE_SHOW_ALL = 'Show all'
export const PIECE_SHOW_LESS = 'Show less'
/** A table on a card shows this many rows (by the card's size) until the owner presses Show all. */
export const TABLE_ROWS_SHOWN: Record<DashboardCardSize, number> = { xs: 3, sm: 5, lg: 8 }
export const TABLE_SHOW_ALL = (total: number) => `Show all ${total}`
export const TABLE_SHOW_FEWER = 'Show fewer'
/** The height of a chart's plot by card size (a small card gets a short one). */
export const CHART_HEIGHT: Record<DashboardCardSize, string> = { xs: 'h-20', sm: 'h-24', lg: 'h-28' }
export const CHART_NO_POINTS = 'Nothing to show.'
export const chartLabel = (title: string, count: number, first: string, firstAt: string, last: string, lastAt: string) => `${title}: ${count} points, from ${first} at ${firstAt} to ${last} at ${lastAt}`
export const SOURCES_INTRO =
  'A service the assistant and your panels can read, such as a Pi-hole. Each source is a tool that makes only the reads you allow.'
export const SOURCES_RELOAD_FAILED = 'The sources could not be read again; the list shown may be out of date.'
/** The rail's dot for a source, in words for a screen reader. */
export const SOURCE_STATE_WORDS = { off: 'off', failing: 'a read failed its test', look: 'worth a look', on: 'on' } as const
export const SOURCES_OFF_TITLE = 'Sources are switched off'
export const SOURCES_OFF_BODY = 'Saved sources are kept, but no chat or panel can read them until the module is on.'
export const SOURCE_ADD = 'Add a source'
export const SOURCE_SAVE_ADD = 'Add source'
export const SOURCE_SAVE_EDIT = 'Save'
export const SOURCE_TEST = 'Test'
export const SOURCE_CANCEL = 'Cancel'
export const SOURCE_REMOVE = 'Remove'
export const SOURCE_EDIT = 'Edit'
export const SOURCE_EMPTY = 'No sources yet.'
export const SOURCE_NO_READS = 'No reads yet, so the assistant cannot use it: press Edit and add one (the key is kept).'
export const SOURCE_FIELD_NAME = 'Name'
export const SOURCE_FIELD_NAME_HINT = 'Lowercase letters, digits and dashes. The tool is called source__ and this name.'
export const SOURCE_FIELD_ABOUT = 'What it is'
export const SOURCE_FIELD_ABOUT_HINT = 'One line the assistant reads to know when to use it.'
export const SOURCE_FIELD_URL = 'Address'
export const SOURCE_FIELD_URL_HINT = 'The service itself, such as http://192.168.50.10:8096: no path to a read and no query. Each read below adds its path.'
export const SOURCE_AUTH_LABEL = 'Sign-in'
export const SOURCE_AUTH_LABELS: Record<SourceAuthKind, string> = { none: 'None', bearer: 'Bearer token', basic: 'Password', header: 'Named header', query: 'Key in the address', exchange: 'Key for a token', steps: 'Sign-in steps' }
/** The exchange sign-in (ADR-0146): the key is traded for a short-lived token at a path of the same service. */
export const SOURCE_FIELD_TOKEN_PATH = 'Token path'
export const SOURCE_FIELD_TOKEN_SCHEME = 'Scheme'
export const SOURCE_TOKEN_HINT = 'The key is sent once to this path and traded for a token that reads carry. The token stays in memory and is renewed before it ends.'
/** Known services (ADR-0146): a gallery a new source can start from. */
export const SOURCE_PRESETS_LABEL = 'Cloud services'
export const SOURCE_PRESETS_HINT = 'Fills in the address, the sign-in and the reads. You sign in with your own key or account, press Test and save.'
/** The add screen's own choice: any service, typed in by hand. */
export const SOURCE_ANY_TITLE = 'Your own address'
export const SOURCE_ANY_ABOUT = 'A service on your network or the internet with a JSON API: you fill in its address, sign-in and reads.'
export const SOURCE_ANY_USE = 'Fill in a service'
export const SOURCE_CHOOSE_AGAIN = 'Other choices'
/** Web services found on the network (plan http-sources-from-the-network): the first group of a new source's choice. */
export const FOUND_TITLE = 'Found on your network'
export const FOUND_HINT = 'Devices on your network that answer on a web port. Pick one: its address is filled in and its endpoints are looked for.'
export const foundFrom = (scanned: string, heard: string) =>
  [scanned ? `the last scan ${scanned}` : '', heard ? `Nearby ${heard}` : ''].filter(Boolean).join(' and ').replace(/^./, (c) => `From ${c}`) + (scanned || heard ? '.' : '')
export const FOUND_LOOK = 'Look again'
export const FOUND_LOOKING = 'Looking…'
export const FOUND_LOOK_HINT_OFF = 'Reads the device list again. Switch Nearby on in Network to also ask devices what they are.'
export const FOUND_EMPTY_TITLE = 'No web services found yet'
export const FOUND_EMPTY_BODY = 'A network scan lists the ports each device has open, and Nearby hears what devices advertise. Run a scan, then look again.'
export const FOUND_OPEN_NETWORK = 'Open Network'
export const FOUND_USE = 'Use'
export const foundUseLabel = (device: string, address: string) => `Start a source from ${device} at ${address}`
export const FOUND_ADDED = 'Added'
export const foundAddedLabel = (name: string) => `Already a source: open ${name}`
export const FOUND_WEB_SERVICE = 'Web service'
export const foundUsually = (kind: string) => `Usually ${kind}`
const FOUND_BY: Record<'scan' | 'nearby' | 'both', string> = { scan: 'the last scan', nearby: 'Nearby', both: 'the last scan and Nearby' }
export const foundSeenBy = (by: 'scan' | 'nearby' | 'both') => `Found by ${FOUND_BY[by]}`
export const FOUND_FILTER = 'Filter by name, address or kind'
export const foundShowAll = (n: number) => `Show all ${n}`
export const FOUND_SHOW_FEWER = 'Show fewer'
export const foundCount = (n: number) => (n === 1 ? '1 web service found' : `${n} web services found`)
/** The Network page's device row: a web port as the start of a source. */
export const DEVICE_USE_AS_SOURCE = 'Use as a source'
export const deviceUseAsSourceLabel = (port: number) => `Start a source from port ${port} of this device`
/** The headings sources and known services are grouped under, in the order they are shown (the server keeps the same ids). */
export const SOURCE_CATEGORIES = [
  { id: 'health', label: 'Health & fitness' },
  { id: 'media', label: 'Media' },
  { id: 'home', label: 'Home & devices' },
  { id: 'network', label: 'Network & servers' },
  { id: 'other', label: 'Other' },
] as const satisfies readonly { id: SourceCategory; label: string }[]
export const SOURCE_CATEGORY_LABEL = 'Category'
export const SOURCE_CATEGORY_HINT = 'The heading it is listed under.'
export const SOURCE_PANELS_ONLY_TAG = 'panels only'
export const SOURCE_PRESET_USE = 'Use'
export const sourcePresetUse = (title: string) => `Use ${title}`
export const SOURCE_PRESET_KEY_LINK = 'Make a key'
export const sourcePresetKeyLink = (title: string) => `Make a key for ${title} (opens in a new tab)`
/** How a source is used: how often it may be asked, and whether a chat may read it. */
export const SOURCE_USE = 'Use'
export const SOURCE_EVERY_LABEL = 'Ask it at most'
export const SOURCE_EVERY_HINT = 'However many cards and chats want it, one read is made at most this often; the rest share it.'
export const SOURCE_EVERY_OPTIONS: ReadonlyArray<{ value: number; label: string }> = [
  { value: 0, label: 'Every 30 seconds' }, { value: 300, label: 'Every 5 minutes' }, { value: 900, label: 'Every 15 minutes' }, { value: 3600, label: 'Every hour' }, { value: 21600, label: 'Every 6 hours' },
]
export const SOURCE_CHAT_LABEL = 'The assistant can read it in a chat'
export const SOURCE_CHAT_HINT = 'Off keeps it for dashboard panels only: its data reaches the screen and never a model.'
export const SOURCE_CHAT_DETAILS = 'When on, read results go to the chat\'s model, so to the provider for a cloud model. Keep personal data such as health readings for panels.'
export const SOURCE_KEY_ENDS_SOON_TITLE = 'The key ends within a day'
export const SOURCE_KEY_ENDS_SOON_BODY = 'The service gave a token that ends early, which it does when the key itself is about to end. Make a new key and type it in Connection.'
/** A read's path may name a day the reader fills in (ADR-0146). */
export const SOURCE_DATE_PLACES_HINT = 'A path may hold {date:today}, {date:yesterday}, {date:month_start} or {date:-N} (N days ago, up to 31): filled in as YYYY-MM-DD when the read is made.'
export const SOURCE_FIELD_HEADER = 'Header name'
/** A key in the address (ADR-0114): the one query parameter the service reads it from. */
export const SOURCE_FIELD_PARAM = 'Parameter name'
export const SOURCE_PARAM_HINT = 'The key is added to the address as this parameter at read time. It\'s never saved in the address or shown.'
export const SOURCE_FIELD_SECRET = 'Key'
/** The one field of a basic sign-in: typed as user:password, sealed whole. */
export const SOURCE_FIELD_SECRET_BASIC = 'User and password'
export const SOURCE_SECRET_BASIC_HINT = 'Type it as user:password.'
export const SOURCE_SECRET_KEEP = 'Leave empty to keep the stored key.'
export const SOURCE_SECRET_NEW = 'Sealed on this computer; it never comes back to the screen.'
export const SOURCE_SECRET_HOST_CHANGED = 'The address or the sign-in changed, so the key must be typed again.'
export const SOURCE_READS_LABEL = 'Reads'
export const SOURCE_READS_HINT = 'One request each: a name the assistant picks it by, and its path under the address. A GET, or a POST with a fixed body.'
/** A POST read (ADR-0115): a service that takes its question only in a body, such as GraphQL or a search. */
export const SOURCE_READ_METHOD = 'Request'
export const SOURCE_READ_BODY = 'Body (JSON)'
export const SOURCE_READ_BODY_HINT = 'Sent as written; the assistant can\'t change it. Never put a key here. A POST is never retried.'
export const SOURCE_METHOD_LABELS = { GET: 'GET', POST: 'POST' } as const
export const SOURCE_READ_ADD = 'Add a read'
export const SOURCE_READ_NAME = 'Read name'
export const SOURCE_READ_PATH = 'Path'
export const SOURCE_READ_TEST = 'Test this read'
export const SOURCE_FIELDS_LABEL = 'Values to pick out'
export const SOURCE_FIELDS_HINT = 'Optional. Test the read, then click a value in its answer, or type a path such as MovieCount or items[0].name. With none, the whole answer is read.'
export const SOURCE_UNIT_HINT = 'Unit is what the service sends: ticks, ms, s, min, h, d (a time) or B, KB, MB, GB, TB (a size). A card then shows 1h 29m or 4.7 GB.'
export const SOURCE_FIELD_ADD = 'Add a value by hand'
export const SOURCE_PICK_HINT = 'Click a value to pick it out.'
export const SOURCE_TEST_OK = 'It answered.'
export const SOURCE_SAMPLE = 'What it answered'
export const sourceRemoveTitle = (name: string) => `Remove ${name}?`
export const SOURCE_REMOVE_MESSAGE = 'Chats and panels can no longer read it. A panel that reads it shows a problem until it is changed.'

/** The name every HTTP source's tool starts with: source__<name>. */
export const SOURCE_TOOL_PREFIX = 'source__'

export const PANELS_TITLE = 'Panels'
export const PANELS_EMPTY = 'No panels yet. Press New panel, have a widget built, or start from a source below.'
export const PANELS_OFF_TITLE = 'Panels are switched off'
export const PANELS_OFF_BODY = 'Saved panels are kept, but their cards show nothing until the module is on.'
export const panelRemoveTitle = (title: string) => `Remove the panel ${title}?`
export const PANEL_REMOVE_MESSAGE = 'Its card goes from every board.'
export const PANEL_REFRESH_LABEL = 'Refresh'
export const PANEL_REFRESH_CHOICES: readonly { value: PanelRefresh; label: string }[] = [
  { value: 'manual', label: 'When I open it' },
  { value: 60, label: 'Every minute' },
  { value: 300, label: 'Every 5 minutes' },
  { value: 900, label: 'Every 15 minutes' },
  { value: 1800, label: 'Every 30 minutes' },
  { value: 3600, label: 'Every hour' },
  { value: 21600, label: 'Every 6 hours' },
  { value: 86400, label: 'Once a day' },
]
export const PANEL_SETTINGS = 'Settings'
export const PANEL_REFRESH_NOW = 'Refresh'
export const SOURCES_LINE = 'Services your assistant and panels can read.'
export const SOURCE_READS_EMPTY = 'No reads yet. Press Find reads, or add a path from the service\'s documentation.'
export const SOURCE_FILTER = 'Find a source'
export const SOURCE_BACK = 'Sources'
export const SOURCE_PICK = 'Choose a source on the left to see its connection and reads, or add one.'
export const SOURCE_CONNECTION = 'Connection'
export const SOURCE_DISCARD = 'Discard changes'
export const SOURCE_UNSAVED = 'Unsaved changes'
export const SOURCE_TURN_OFF = 'Turn off'
export const SOURCE_TURN_ON = 'Turn on'
/** The Connection section folded to one line: where the source is and how it signs in. */
export const connectionSummary = (f: { url: string; auth_kind: string; auth_header: string; cert_pem: string }, hasKey: boolean): string => {
  const how = f.auth_kind === 'none' ? 'No sign-in' : `${f.auth_kind === 'header' ? `${f.auth_header || 'Header'} key` : f.auth_kind === 'query' ? `Key in ${f.auth_header || 'the address'}` : f.auth_kind === 'basic' ? 'User and password' : f.auth_kind === 'exchange' ? 'Key traded for a token' : f.auth_kind === 'steps' ? 'Signs in with steps' : 'Bearer key'}${hasKey ? (f.auth_kind === 'steps' ? ', account saved' : ' saved') : ''}`
  return /^https:/i.test(f.url.trim()) && f.cert_pem.trim() ? `${how}, certificate trusted` : how
}
/** A source's certificate (ADR-0111): the one an https service must present, trusted by its fingerprint. */
export const SOURCE_CERT_LABEL = 'Certificate'
export const SOURCE_CERT_NONE = 'Uses the certificates this computer knows. If the service made its own, test a read: it offers the one it uses.'
export const SOURCE_CERT_PASTE = 'Paste a certificate instead'
export const SOURCE_CERT_PASTE_LABEL = 'Certificate text'
export const SOURCE_CERT_PASTE_HINT = 'The text from -----BEGIN CERTIFICATE----- to -----END CERTIFICATE-----. Saving checks it and shows who it names.'
export const SOURCE_CERT_REMOVE = 'Stop trusting it'
export const SOURCE_CERT_ONLY = 'Accepts only this certificate, whatever name it carries. If the service gets a new one, trust it again.'
export const SOURCE_UNTRUSTED_TITLE = 'This service uses a certificate your computer does not know'
export const SOURCE_UNTRUSTED_WHY = 'A service on your own network usually makes its own. Trust it only if this is your service.'
export const SOURCE_UNTRUSTED_CHANGED_TITLE = 'This service now uses a different certificate'
export const SOURCE_UNTRUSTED_CHANGED_WHY = 'A reinstall or a renewal does this. It can also mean something else answers at this address, so check before you trust the new one.'
export const SOURCE_UNTRUSTED_TRUST = 'Trust this certificate'
export const SOURCE_CERT_FIELDS = { subject: 'Issued to', issuer: 'Made by', expires: 'Valid until', fingerprint: 'Fingerprint' } as const
export const SOURCE_CERT_SELF = 'Itself'
export const sourceCertExpiry = (iso: string, expired: boolean): string => {
  const day = new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'long', year: 'numeric' })
  return expired ? `Expired on ${day}` : day
}
export const SOURCE_WATCHING = 'Watching'
/** A card that shows its last good reading in place of a failed one. */
export const PIECE_KEPT_AGE = (age: string) => `Last good reading, ${age}.`
export const PIECE_KEPT_NOTHING = 'Last reading kept. The latest refresh found nothing:'

// A source whose read worked and now gets a 404 (ADR-0113): the service probably renamed its paths.
export const SOURCE_MOVED_TITLE = 'A read may have moved'
export const sourceMovedWhy = (names: string[]) =>
  `${names.length === 1 ? 'The read' : 'The reads'} ${names.join(', ')} answered before and now ${names.length === 1 ? 'says' : 'say'} not found. The service may have renamed ${names.length === 1 ? 'it' : 'them'} after an update.`
export const SOURCE_DISCOVER_AGAIN = 'Find reads again'

// The usual panel of a service (ADR-0113): offered when the source already reads what that panel shows (on the Panels page, ADR-0147).
export const sourceTemplateAdded = (title: string) => `The panel ${title} is added to Home`
export const SOURCE_TEMPLATE_FAILED = 'The panel could not be added.'
export const sourceReadsCount = (n: number) => (n === 1 ? '1 read' : `${n} reads`)
export const SOURCE_VALUES_NONE = 'No value is picked yet. Test the read, then click the values you want in its answer.'
export const SOURCE_PATH_ADVANCED = 'Add a value by its path'
export const SOURCE_PATH_ADD = 'Add'
export const PANEL_DELETE = 'Delete panel'
export const PANEL_SETTINGS_SAVED = 'Setting saved'
/** Removing a part of a panel's card (the board in Edit): it edits the panel, so it leaves every board that shows the panel. */
/** The × on a piece: it edits the saved panel, so the change shows everywhere the panel is shown. */
export const pieceRemoveLabel = (title: string) => `Remove ${title} from the panel (everywhere it is shown)`
export const pieceRemoved = (title: string) => `Removed ${title} from this panel`
export const PIECE_REMOVE_FAILED = 'The part was not removed.'
/** What a picture part says when its image is not an address the page may draw. */
export const PIECE_NOT_A_PICTURE = 'The answer is not a picture.'
export const LAST_PIECE_CONFIRM = { title: 'Delete this panel?', message: 'This is the last part of the panel, so removing it deletes the panel from every board.', confirmText: 'Delete the panel' } as const
export const panelDeleted = (title: string) => `${title} is deleted`
export const PANEL_FIX = 'Fix with the assistant'
export const SERVER_ASK = 'Ask the assistant'
export const SERVER_ASK_HINT = 'Puts a message in the assistant. It can read what is saved but cannot change a server: it tells you what to edit.'
export const SOURCE_FIX_HINT = 'Puts a message in the assistant. It checks what is saved and offers a corrected source for you to review.'
export const PANEL_FIX_HINT = 'Puts a message in the assistant. It checks what is saved and offers a corrected card for you to review.'
export const PANEL_SAVE_SETTINGS = 'Save'
export const PANEL_SETTINGS_HINT = 'Saving asks for your passphrase, like every panel change.'

// Panel buttons (ADR-0099): each runs one MCP tool once, only when pressed, after a confirmation and the passphrase.
export const PANEL_ACTIONS_LABEL = 'Buttons'
export const PANEL_ACTION_RUN = 'Run it'
export const panelActionTitle = (label: string) => `Press “${label}”?`
export const panelActionMessage = (tool: string, args: string) =>
  `It runs ${tool}${args ? ` with ${args}` : ''} once, now. You are asked for your passphrase. Nothing runs again until you press it again.`
export const PANEL_ACTION_DONE = 'Done'
export const PANEL_ACTION_FAILED = 'It did not work'
/** How many panels this browser remembers the picked options of. */
export const PANEL_PICKS_KEPT = 50
export const PANEL_DRAFT_CHOICES = 'You pick from these lists on the card. Adding it approves every value in them:'
export const SCRIPT_DRAFT_CHOICES = 'You pick from these lists on its panel. Adding the script approves every value in them:'
export const choiceSets = (name: string) => `sets ${name} to one of:`
export const PANEL_DRAFT_ACTIONS = 'Buttons, each run only when you press it and give your passphrase:'
// A button that asks for values when pressed (typed at the press, never by the assistant).
export const PANEL_ACTION_NEXT = 'Next'
export const PANEL_ACTION_CANCEL = 'Cancel'
export const PANEL_INPUT_MAX = 200
export const panelActionFormLabel = (label: string) => `Values for “${label}”`
export const panelActionMissing = (label: string) => `${label} needs a value.`
export const panelActionNotNumber = (label: string) => `${label} needs a number.`
export const panelDraftAsks = (labels: string[]) => `asks you for: ${labels.join(', ')}`

// Finding reads in a service's API description (ADR-0099).
export const SOURCE_DISCOVER = 'Find reads'
export const SOURCE_DISCOVER_HINT = 'Looks for an OpenAPI description (such as /openapi.json) or the path you type. For a home-network device without one, it tries common device paths (WLED, Shelly, Hue and more). Nothing is saved until you save.'
export const sourceProbeFound = (n: number) => (n === 1 ? 'No API description. 1 usual device path answered with data:' : `No API description. ${n} usual device paths answered with data:`)
export const SOURCE_PROBE_NONE = 'No API description, and no usual device path answered with data.'
export const SOURCE_PROBE_LOCKED = 'These answered, but only with a sign-in. Set the sign-in in Connection, then look again:'
export const SOURCE_PROBE_PARTIAL = 'The device was slow, so not every path was asked.'
export const SOURCE_PROBE_USUALLY = 'The names say what a path usually is on such a device: press Test on a read to see what this one answers.'
export const SOURCE_DISCOVER_RUN = 'Look for reads'
export const SOURCE_DISCOVER_PATH = 'Description path (optional)'
export const SOURCE_DISCOVER_FILTER = 'Filter'
export const sourceDiscoverFound = (n: number, title?: string, version?: string) =>
  `${title ? `${title}${version ? ` ${version}` : ''}: ` : ''}${n === 1 ? '1 read' : `${n} reads`} that need no value`
export const sourceDiscoverNeed = (n: number) => `${n} more need a value (such as an id in the path), so they are not listed.`
export const sourceDiscoverMore = (n: number) => `${n} more are not listed; type a filter or add them by hand.`
export const sourceDiscoverAdd = (n: number) => (n === 1 ? 'Add 1 read' : `Add ${n} reads`)

// The width a panel's card starts at on the dashboard (twelve columns), from what it shows (ADR-0100): one reading a quarter of the row, a
// few readings more, a list, chart or table half, a table of more than a few columns two thirds. The owner can still change it under Edit.
export const PANEL_CARD_COLS = { one: 3, two: 4, few: 6, many: 8, wide: 6, wideTable: 8 } as const satisfies Record<string, DashboardCols>
/** The most readings (numbers, statuses, texts) a card of PANEL_CARD_COLS.few holds. */
export const PANEL_FEW_READINGS = 4
/** The most columns a table fits in a card of PANEL_CARD_COLS.wide. */
export const PANEL_NARROW_TABLE_COLUMNS = 3

// The read explorer (plan panels-redesign-and-read-explorer, F1): a test's answer to search, browse as a tree or a table, and pick from.
export const EXPLORER_PICK = '+ pick'
export const EXPLORER_MORE = 'Show more'
export const explorerMoreLeft = (n: number) => `${n} more`
export const EXPLORER_TABLE = 'Table'
export const EXPLORER_TREE = 'Tree'
export const EXPLORER_AS_CHART = 'Chart'
export const EXPLORER_AS_LIST = 'List'
export const explorerColumnActions = (column: string) => `Make a piece of ${column}`
export const EXPLORER_SEARCH = 'Search keys and values'
export const EXPLORER_NO_HITS = 'Nothing in the answer matches.'
export const explorerHitCount = (n: number) => (n === 1 ? '1 value found' : `${n} values found${n >= 100 ? ' (the first 100)' : ''}`)
export const sourceAsked = (path: string) => `Asked ${path}`

// The source page's reads (F2): their last test, and the way to the panel builder.
export const SOURCE_TEST_ALL = 'Test all'
export const SOURCE_READ_NOT_TESTED = 'not tested'
export const SOURCE_READ_FAILED = 'failed'
export const SOURCE_MAKE_PANEL = 'Make a panel from this source'
export const SOURCE_MAKE_PANEL_SAVE_FIRST = 'Save the source first, then make a panel from it.'

// The Panels page (F3).
export const PANELS_NEW = 'New panel'
/** The title a panel takes from its sources while the owner has typed none: one read, one source, two sources, or more. */
export const panelAutoTitle = (names: readonly string[], read: string): string =>
  names.length === 0 ? '' : names.length === 1 ? (read ? `${names[0]} ${read}` : names[0]!) : names.length === 2 ? `${names[0]} and ${names[1]}` : `${names[0]} and ${names.length - 1} more`
export const PANELS_YOURS = 'Your panels'
export const PANELS_START = 'Start a panel from a source'
export const panelsCount = (label: string, n: number) => `${label} · ${n}`
export const PANELS_BUILD = 'Build a panel'
export const panelsBuildFrom = (source: string) => `Build a panel from ${source}`
export const panelsReads = (n: number) => (n === 1 ? '1 read' : `${n} reads`)
export const panelsAddReady = (title: string) => `Add the ready panel ${title}`
export const PANELS_ALL = 'All'
export const PANELS_FILTER = 'Show the panels and sources of'
export const PANELS_SEARCH = 'Find a panel or source'
export const PANELS_LAYOUT = 'Show your panels as'
export const PANELS_LAYOUTS = [{ value: 'list', label: 'List' }, { value: 'cards', label: 'Cards' }] as const satisfies readonly { value: PanelsLayout; label: string }[]
export const PANELS_NONE_MATCH = 'Nothing here matches. Pick All or clear the search.'
export const PANEL_PREVIEW = 'Preview'
export const PANEL_ON_HOME = 'On Home'
export const PANEL_PUT_ON_HOME = 'Put on Home'
export const PANEL_EDIT = 'Edit'
export const PANEL_DUPLICATE = 'Duplicate'
export const PANEL_RENAME = 'Rename'
export const panelRenamed = (title: string) => `Renamed to ${title}`
export const PANEL_DETAILS = 'Details'
/** The row menu's fresh read; the server allows one at most every 30 s per panel. */
export const PANEL_REFRESH_NOW_MENU = 'Refresh now'
export const panelRefreshed = (title: string) => `${title} is read again`
export const panelUpdated = (ago: string) => `updated ${ago}`
export const PANEL_REMOVE = 'Remove'
export const panelDuplicated = (title: string) => `${title} is copied`
export const panelCopyTitle = (title: string) => `${title} (copy)`.slice(0, 60)
export const PANEL_HEALTH_WORDS = { loading: 'reading', ok: 'ok', kept: 'last good reading', failing: 'failing' } as const
export const panelEvery = (seconds: number, manual?: boolean) =>
  manual ? 'when you press Refresh' : seconds >= 3600 && seconds % 3600 === 0 ? `every ${seconds / 3600} h` : seconds >= 60 ? `every ${Math.round(seconds / 60)} min` : `every ${seconds} s`

// The panel builder (F4).
export const BUILDER_NEW_TITLE = 'New panel'
export const builderEditTitle = (title: string) => `Edit ${title}`
export const BUILDER_DATA = 'Data'
export const BUILDER_PANEL = 'Panel'
export const BUILDER_SOURCE = 'Source'
export const BUILDER_READS = 'Reads'
export const BUILDER_CHOOSE = 'Choose…'
export const BUILDER_SEVERAL = 'Pick a read, then tap the values you want. A panel can mix several reads and sources (up to 8); what you picked stays when you open another.'
export const builderPicked = (n: number) => `${n} picked`
export const BUILDER_TITLE = 'Title'
export const BUILDER_REFRESH = 'Refresh'
export const BUILDER_PIECES = 'Pieces'
export const builderPieceCount = (n: number, max: number) => `${n} of ${max}`
export const BUILDER_NO_PIECES = 'No pieces yet. Pick a read and tap the values you want.'
export const BUILDER_PREVIEW = 'Preview'
export const BUILDER_PREVIEW_EMPTY = 'The preview shows here once the panel has a piece.'
export const BUILDER_PUT_ON_HOME = 'Put on Home'
export const BUILDER_SAVE = 'Save'
export const BUILDER_CANCEL = 'Cancel'
export const builderSaved = (title: string) => `${title} is saved`
export const BUILDER_SAVE_FAILED = 'The panel was not saved.'
export const BUILDER_READ_FAILED = 'The source could not be read.'
export const BUILDER_NOT_FOUND = 'There is no panel by that name. It may have been removed.'
export const BUILDER_TITLE_NEEDED = 'Give the panel a title.'
export const BUILDER_PIECE_TITLE = 'Label'
export const BUILDER_PIECE_KIND = 'Shows as'
export const BUILDER_PIECE_UNIT = 'Unit'
export const builderMoveUp = (title: string) => `Move ${title} up`
export const builderMoveDown = (title: string) => `Move ${title} down`
export const builderRemovePiece = (title: string) => `Remove ${title}`
export const BUILDER_MAX_PIECES = 8
export const BUILDER_KIND_LABELS = { number: 'Number', status: 'Status', text: 'Text', list: 'List', table: 'Table', chart: 'Chart', image: 'Picture' } as const
export const BUILDER_REFRESH_CHOICES = [
  { value: 60, label: 'every minute' },
  { value: 300, label: 'every 5 minutes' },
  { value: 900, label: 'every 15 minutes' },
  { value: 3600, label: 'every hour' },
  { value: 0, label: 'only when I press Refresh' },
] as const
export const builderFloorNote = (source: string, seconds: number) => `${source} is read at most ${panelEvery(seconds)}, so a faster refresh shows the same reading.`
export const CATALOGUE_NEW_PANEL = 'Make a new panel'
export const CATALOGUE_SEARCH = 'Find a card'
export const CATALOGUE_NONE_MATCH = 'No card matches.'
