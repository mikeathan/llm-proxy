import type { TrustFinding } from './agentHousekeeping'
/** An HTTP source and a dashboard panel, as the Agents stack keeps them (plans sources-and-panels, services-and-panel-fixes; ADR-0098). */

/** How a source signs in. 'query' sends the key as one named query parameter (ADR-0114): for a service that takes it nowhere else. */
export type SourceAuthKind = 'none' | 'bearer' | 'basic' | 'header' | 'query' | 'exchange' | 'steps'

/** A field or a header of a sign-in step, or a header every read sends. The value may hold {secret:name}, {value:name} and {step:name}. */
export interface SignInPair {
  name: string
  value: string
}

/** Where a step's result is: the answer's body (empty), a header, or a claim of a JWT an earlier result holds. */
export type SignInResultFrom = '' | 'header' | 'claim'

/** A value a step keeps from its answer. A plain one is no secret: a read may use it ({auth:name}) and a test shows it. */
export interface SignInResult {
  name: string
  from?: SignInResultFrom
  path: string
  plain?: boolean
}

/** An answer the owner gave words to: when the body's value at path equals `equals`, the sign-in fails with `says`. */
export interface SignInError {
  path: string
  equals: string
  says: string
}

/** A value of the sign-in that is no secret (an app's public key, a region); with choices the form offers only those. */
export interface SignInValue {
  name: string
  value: string
  choices?: string[]
}

/** How a step sends its fields: a form, or a JSON object of strings. Empty sends no body. */
export type SignInBody = '' | 'form' | 'json'

/** One request of a sign-in (ADR-0149). */
export interface SignInStep {
  name: string
  method: 'GET' | 'POST'
  url: string
  body?: SignInBody
  fields?: SignInPair[]
  headers?: SignInPair[]
  results: SignInResult[]
  errors?: SignInError[]
}

/** A source's sign-in steps: the names of its secrets (never their values), its plain values, the steps, the headers every read sends. */
export interface SourceSignIn {
  secrets: string[]
  values?: SignInValue[]
  steps: SignInStep[]
  send: SignInPair[]
  limited?: number[]
}

/** One step of a test: whether it worked, the results it found by name, the values of its plain results, and the failure in fixed words. */
export interface SignInStepOutcome {
  name: string
  ok: boolean
  found?: string[]
  plain?: Record<string, string>
  error?: string
}

/** How a read asks: GET, or a POST with a fixed body (ADR-0115). */
export type SourceMethod = 'GET' | 'POST'

export interface SourceField {
  label: string
  path: string
  /** The unit the service sends the number in (ticks, ms, s, min, h, d, B, KB, MB, GB, TB); a time or a size is drawn as 1h 29m or 4.7 GB. */
  unit?: string
}

/** One named read of a source: a path (and query) under its base address, what it answers, and the values picked out of its answer. */
export interface SourceRead {
  name: string
  /** Another read of the same source whose picked values fill the {label} places in the path (ADR-0110). */
  from?: string
  path: string
  about?: string
  /** GET when absent. A POST sends `body`, fixed when the read was saved. */
  method?: SourceMethod
  body?: string
  fields?: SourceField[]
}

/** A certificate as the owner is shown it, to decide whether to trust it. */
export interface SourceCertificate {
  pem: string
  subject: string
  issuer: string
  names?: string[]
  expires: string
  expired?: boolean
  /** SHA-256 as pairs of hex digits, the way a service's own screen shows it. */
  fingerprint: string
  self_signed?: boolean
}

/** A read that failed on the service's certificate: the certificate it presented, and whether the source already trusted another. */
export interface SourceUntrusted {
  certificate: SourceCertificate
  changed?: boolean
}

/** One saved source (a service) as the server shows it: its base address, sign-in and reads; never the sign-in value. */
/** The headings sources are grouped under; the server keeps the same fixed set (sources.Categories). */
export type SourceCategory = 'health' | 'media' | 'home' | 'network' | 'other'

/** One heading of a grouped list: its category, its words and what is under it. */
export interface SourceGroup<T> {
  id: SourceCategory
  label: string
  items: T[]
}

export interface HttpSource {
  name: string
  about?: string
  url: string
  host: string
  enabled: boolean
  auth_kind: SourceAuthKind
  auth_header?: string
  /** The exchange sign-in (ADR-0146): where the key is traded for a token, and the word before the key in that request. */
  token_path?: string
  token_scheme?: string
  has_secret: boolean
  /** The steps of a steps sign-in (no secret in them), and the hosts each secret is sent to. */
  sign_in?: SourceSignIn
  secret_hosts?: Record<string, string[]>
  /** The least time in seconds between two requests for one read; absent is the reader's own 30 s. */
  every?: number
  /** Kept for dashboard panels only: the assistant does not read it in a chat. */
  panels_only?: boolean
  /** The heading the list shows it under; absent is Other. */
  category?: SourceCategory
  /** The service cut the last token short: the key ends within a day. */
  key_ends_soon?: boolean
  reads: SourceRead[]
  tool: string
  /** The one certificate an https service must present (public PEM), and who it names; absent when the source trusts none. */
  cert_pem?: string
  certificate?: SourceCertificate
  /** What the trust check found about the entry. */
  findings?: TrustFinding[]
  /** The reads that answered before and now get a 404: the service probably renamed them, so its API description is the place to look again. */
  moved?: string[]
  /** The usual panels this source can have now, each ready to save as it is (ADR-0113). */
  templates?: PanelTemplate[]
}

/** One offered panel for a source: a title and a panel with no id yet. */
export interface PanelTemplate {
  id: string
  title: string
  panel: PanelDef
}

export interface SourcesAnswer {
  enabled: boolean
  sources: HttpSource[]
  /** The known services the form can start from (ADR-0146). */
  presets?: SourcePreset[]
}

/** A known service: what it is, where the owner makes its key, and the entry the form starts from (never a key). */
export interface SourcePreset {
  id: string
  title: string
  about: string
  key_help: string
  key_url: string
  note?: string
  entry: HttpSource
}

/** What a form sends. `secret` is sent only when typed; leaving it out keeps the stored one. */
export interface SourceBody {
  name: string
  about?: string
  url?: string
  enabled?: boolean
  auth_kind?: SourceAuthKind
  auth_header?: string
  token_path?: string
  token_scheme?: string
  every?: number
  panels_only?: boolean
  category?: SourceCategory
  secret?: string
  /** A steps sign-in, and its secrets as typed (all of them, or none to keep the stored ones). */
  sign_in?: SourceSignIn
  secrets?: Record<string, string>
  /** The certificate to trust; empty trusts what the system trusts. Always sent, so removing it saves. */
  cert_pem?: string
  reads?: SourceRead[]
  /** The read the test route makes; the first when empty. */
  read?: string
  /** Where the discover route looks for the API description; empty tries the usual places. */
  spec_path?: string
}

/** One read an API description offers: its path under the address, a name the form can save, and what it answers. */
export interface SourceCandidate {
  path: string
  name: string
  about?: string
}

/** What the discover route found, or why not. */
export interface SourceDiscoverAnswer {
  ok: boolean
  problem?: string
  untrusted?: SourceUntrusted
  found?: {
    spec_path: string
    title?: string
    version?: string
    reads: SourceCandidate[]
    need_values?: number
    more?: number
    findings?: TrustFinding[]
    /** No description was found: `reads` are the usual device paths that answered with data, `locked` those that asked for a sign-in. */
    probed?: boolean
    locked?: SourceCandidate[]
    /** The device was slow and the probe's time limit ended it before every path was asked. */
    partial?: boolean
  }
}

export interface SourceValue {
  label: string
  value: unknown
  unit?: string
  missing?: boolean
}

/** One test of a read: whether it worked, a warning when it answered without any of its values, the values, and the answer to pick from. */
export interface SourceTestAnswer {
  ok: boolean
  read?: string
  problem?: string
  /** Set when the problem is the service's certificate: it can be trusted, then the read tried again. */
  untrusted?: SourceUntrusted
  warning?: string
  values?: SourceValue[]
  /** The path the read asked, with its date places filled in. */
  asked?: string
  /** The answer's size in bytes. */
  size?: number
  /** The decoded answer when it is JSON, up to the read's own cap, to draw as a tree. */
  answer?: unknown
  sample?: string
  findings?: TrustFinding[]
  /** Each sign-in step's outcome, for a source that signs in with steps. */
  steps?: SignInStepOutcome[]
}

/** One value of an answer that a search found: its path, its key and its value as short text. */
export interface AnswerHit {
  path: string
  key: string
  text: string
}

/** A list of objects drawn as a table: the keys of plain values its items have, in the order they first appear. */
export interface AnswerTableShape {
  columns: string[]
  rows: number
}

/** What a column of a table in the explorer was asked to become: a chart of it (by the column x) or a list of it. */
export interface AnswerColumnPick {
  list: string
  column: string
  as: 'chart' | 'list'
  x?: string
}

/** How a saved panel stands on the Panels page: still reading, showing what it read, showing an older reading, or failing. */
export type PanelHealth = 'loading' | 'ok' | 'kept' | 'failing'

/** One source the Panels page offers to start a panel from: its category, how many reads it has, and the ready panels it offers to add. */
export interface PanelSourceRow {
  name: string
  category: SourceCategory
  reads: number
  templates: PanelTemplate[]
}

/** What the Panels page's chips show: everything, or one category of source. */
export type PanelsFilter = SourceCategory | 'all' | 'widgets'

/** How the Panels page draws the saved panels: compact rows, or each as Home draws it. */
export type PanelsLayout = 'list' | 'cards'

/** Where a panel piece reads from, as a chip says it: the source or tool, and the read when there is one. */
export interface PieceOrigin {
  tool: string
  label: string
}

export type PieceKind = 'number' | 'status' | 'text' | 'list' | 'table' | 'chart' | 'image'

export interface PanelColumn {
  label: string
  path: string
  unit?: string
}

export interface PanelPiece {
  kind: PieceKind
  title: string
  tool: string
  args?: Record<string, unknown>
  path?: string
  unit?: string
  good?: string[]
  label?: string
  value?: string
  x?: string
  columns?: PanelColumn[]
  /** The path of the reading's own time in the answer. */
  time?: string
  /** Orders the rows of a list by a path in each row, the largest first with a leading "-" (ADR-0174). */
  sort?: string
  /** How many of those rows are kept. */
  top?: number
  /** A number made of the rows' `value`: sum, avg, min, max or count. */
  total?: string
}

/** One button of a panel (ADR-0099): one MCP tool and the arguments it always calls it with. It runs only when the owner presses it. */
export interface PanelAction {
  label: string
  tool: string
  args?: Record<string, unknown>
  /** Values the owner types at each press; the assistant drafts which, never the values. */
  inputs?: PanelInput[]
}

/** One value a button asks for at the press: the tool argument it fills, its label, and text or number. */
export interface PanelInput {
  name: string
  label: string
  kind: 'text' | 'number'
}

/** What a press shows: whether the tool did it, and the start of its answer as plain text. */
export interface PanelPressAnswer {
  ok: boolean
  text: string
}

/** A list the owner picks from on the card (ADR-0162): the argument it sets and the values it may take, all approved when the panel was saved. */
export interface PanelChoice {
  name: string
  label: string
  options: PanelOption[]
}

export interface PanelOption {
  label: string
  value: unknown
}

/** A list as the card draws it: its words, and which option the readings shown were read with. */
export interface PanelChoiceView {
  label: string
  options: string[]
  at: number
}

/** A saved panel. `manual` reads it only when its card is shown and when the owner presses Refresh. */
export interface PanelDef {
  id: string
  title: string
  every?: number
  manual?: boolean
  pieces: PanelPiece[]
  actions?: PanelAction[]
  /** The id of the code this panel runs instead of drawing pieces (ADR-0159): a widget. Its pieces are the readings it is given (ADR-0160), and it has no buttons. */
  widget?: string
  /** The lists the owner picks from on the card. A piece that follows one holds its first option. */
  choices?: PanelChoice[]
}

export interface PanelToolChoice {
  name: string
  title?: string
  source?: string
  description?: string
}

export interface PanelsAnswer {
  enabled: boolean
  panels: PanelDef[]
  tools: PanelToolChoice[]
}

export interface PanelItem {
  label: string
  value?: string
}

export interface PanelPoint {
  x: string | number
  y: number
}

/** What the screen draws for one piece: plain text and numbers only. */
export interface PieceView {
  kind: PieceKind
  title: string
  value?: string
  number?: number
  /** The number behind a value written as a time or a size, in the service's own unit. */
  raw?: number
  unit?: string
  ok?: boolean
  items?: PanelItem[]
  columns?: string[]
  rows?: string[][]
  /** Each cell's number (null for text), so a column sorts by value and not by the text a person reads. */
  keys?: (number | null)[][]
  points?: PanelPoint[]
  /** A picture as a data address (png, jpeg, gif or webp): the only address the page draws a picture from. */
  image?: string
  more?: number
  /** The reading's own time, as the tool gave it. */
  at?: string
  problem?: string
  /** What a reader must know of the reading itself: the rows a ranking or a total had no value for. */
  note?: string
  /** Why the last refresh did not replace this reading: the piece shows its last good reading and this note. */
  kept?: string
  /** When the reading shown instead of a failed one was read, so the card can say how old it is. */
  kept_at?: string
}

export interface PanelView {
  id: string
  title: string
  every: number
  manual?: boolean
  fetched_at: string
  pieces: PieceView[]
  /** The panel's buttons with their exact calls, for the confirmation. */
  actions?: PanelAction[]
  /** The id of the code to run instead of pieces (a widget). */
  widget?: string
  /** The panel's lists, each with the option these readings were read with. */
  choices?: PanelChoiceView[]
}

/** A card a stack's tool asked the chat to show (the tool_card event). */
export interface ToolCardPayload {
  kind: string
  data: unknown
  workspace_id: string
}

/** A panel the assistant proposed, as the chat keeps it: the checked panel, the saved panel it replaces (if any), whose chat it belongs to, and whether it was added. */
export interface PanelDraftCard {
  key: string
  conversationId: string
  workspace_id: string
  panel: PanelDef
  replaces?: { id: string; title: string }
  /** What the service says about the draft (its layout is not the one the assistant wrote). Shown on the card, never saved. */
  note?: string
  added?: boolean
}

/** A source the assistant drafted (the source_draft card): the entry with no key, its host in full, and whether it changes a saved one. */
export interface SourceDraft {
  name: string
  about?: string
  url: string
  host: string
  auth_kind: SourceAuthKind
  auth_header?: string
  cert_pem?: string
  certificate?: SourceCertificate
  reads: SourceRead[]
  changes?: boolean
}

/** A drafted source as the chat keeps it. */
export interface SourceDraftCard {
  key: string
  conversationId: string
  workspace_id: string
  source: SourceDraft
}

/** What the certificate part of a form needs from the form it sits in: an address, the PEM to trust, and who it names when known (a source and an MCP server both have them). */
export interface CertificateTarget {
  url: string
  cert_pem: string
  cert_info?: SourceCertificate
}

/** One read as the form edits it. */
export interface SourceReadForm {
  name: string
  /** The read this one follows, or empty. */
  from: string
  path: string
  about: string
  method: SourceMethod
  /** The fixed JSON body of a POST read; empty for a GET. */
  body: string
  fields: SourceField[]
}

/** What the source form edits. The key is typed only to set or change it. */
export interface SourceForm {
  name: string
  about: string
  url: string
  auth_kind: SourceAuthKind
  auth_header: string
  token_path: string
  token_scheme: string
  secret: string
  /** The sign-in steps of a steps sign-in, else null; `secrets` are the secrets typed by name, never filled from the server. */
  sign_in: SourceSignIn | null
  secrets: Record<string, string>
  /** The least time in seconds between two requests for one read; 0 is the reader's own 30 s. */
  every: number
  /** Kept for dashboard panels only: the assistant does not read it in a chat. */
  panels_only: boolean
  /** The heading the list shows it under; empty is Other and is not sent. */
  category: SourceCategory | ''
  /** The known service the form was started from, for its help line; never sent. */
  preset?: string
  /** The certificate to trust, as PEM text; empty for none. */
  cert_pem: string
  /** Who it names, when known (from the server or from a certificate just trusted); never sent. */
  cert_info?: SourceCertificate
  reads: SourceReadForm[]
}

/** How often a panel card reads its panel: only when shown and on Refresh, or every so many seconds. */
/** How a panel refreshes: only when opened, or every N seconds (30 to 86400). The card offers presets; a period saved some other way (by the assistant) is kept as it is. */
export type PanelRefresh = 'manual' | number

/** Where a dashboard panel card is: reading, showing, its panel gone, or a read that failed. */
export type PanelState = 'loading' | 'ready' | 'removed' | 'failed'

/** What a proposed panel's card is doing. */
export type PanelDraftState = 'idle' | 'previewing' | 'adding' | 'added'

export type SortDir = 'asc' | 'desc'

/** The column a table is sorted by and which way. */
export interface TableSort { col: number; dir: SortDir }

/** One thing a source form still needs before it can be saved: which field, and the words that say what to fill in. */
export interface SourceProblem {
  field: 'name' | 'url' | 'header' | 'token' | 'secret' | 'cert' | 'reads' | 'read-name' | 'read-path' | 'read-body' | 'steps'
  text: string
  /** The read it is about (its place in the form), for the read fields. */
  read?: number
  /** The short words for the "Still needed" line when the field's own words would be wrong (a steps sign-in names its secrets, not "the key"). */
  need?: string
}

/** A web service found on the owner's network (domain/foundServices): the start of a new HTTP source. */
/** Who saw the service: the last scan, Nearby, or both. */
export type FoundBy = 'scan' | 'nearby' | 'both'

/** One web service on one device. */
export interface FoundService {
  key: string
  ip: string
  port: number
  tls: boolean
  /** The address a source starts from: the scheme, the address, and the port unless it is the scheme's own. */
  base: string
  /** The owner's name for the device, else its maker, else its address. */
  device: string
  /** What it usually is, from the fixed tables; absent when nothing says. */
  kind?: string
  category: SourceCategory
  heard: FoundBy
  /** The saved source at this address, when there is one. */
  added?: string
  /** When the device was last seen or heard. */
  seen?: string
}

/** A board the assistant drafted (the board_draft card): sections of panels, each panel one column of its section. Nothing in it is saved. */
export interface BoardDraft {
  title: string
  sections: { title?: string; panels: PanelDef[] }[]
}

/** A board draft as the chat keeps it: whose chat it belongs to and whether it was added. */
export interface BoardDraftCard {
  key: string
  conversationId: string
  workspace_id: string
  board: BoardDraft
  /** What the service says about the draft (which panels are not laid out as the assistant wrote them). Shown on the card, never saved. */
  note?: string
  added?: boolean
}

/** What the menu of a saved panel can do, besides putting it on Home. */
export type PanelMenuAction = 'refresh' | 'rename' | 'duplicate' | 'details' | 'code' | 'remove'
