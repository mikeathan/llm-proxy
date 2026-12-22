import type { PanelChoice } from './panels'
import type { McpSavedRead } from './mcp'
import type { PieceView } from './panels'
/** The Agents · Tools extras (ADR-0110): the trust check's findings, the change ledger, idle items and value watches. */

/** One thing the trust check found, in fixed words: a warning is worth reading before saving, a note is for information. */
export interface TrustFinding {
  level: 'warn' | 'note'
  text: string
}

/** One entry of the change ledger as the screen shows it: what happened, never the item itself. Only the newest can be undone. */
export interface ChangeEntry {
  at: string
  kind: 'source' | 'panel' | 'script'
  name: string
  action: 'added' | 'changed' | 'removed'
  undoable: boolean
}

export interface ChangesAnswer {
  changes: ChangeEntry[]
}

/** What undoing the newest change did; a note asks for a key again when a removed source had one. */
export interface UndoAnswer {
  undone: string
  note?: string
}

export type IdleKind = 'source' | 'panel' | 'server'

/** A saved item that has gone unused for a month, or that the owner chose to keep. */
export interface IdleItem {
  kind: IdleKind
  name: string
  idle_days?: number
  kept?: boolean
}

export interface IdleAnswer {
  items: IdleItem[]
  idle_after_days: number
}

/** The lines a value watch can draw over a number. */
export type WatchOp = 'above' | 'below' | 'changes' | 'moves'

/** The number a card shows, as a watch can look at it: which source read and which picked value (by its path in the answer). */
export interface WatchTarget {
  source: string
  read: string
  /** The picked value's path in the answer: a watch is tied to it, so renaming the value's label does not break the watch. */
  field: string
  label: string
  unit?: string
  /** Set for a time or a size, which the stack compares in seconds or bytes: the line is typed in a unit and converted. */
  kind?: UnitKind
}

/** What a number measures when the stack converts it: a time (kept in seconds) or a size (kept in bytes). */
export type UnitKind = 'duration' | 'size'

/** One unit a line can be typed in, and how many base units (seconds or bytes) it is. */
export interface UnitChoice {
  label: string
  factor: number
}

/** One value watch: a number a source's read picks, a line, and how often (seconds, 300 to 86400). */
export interface ValueWatch {
  id: string
  label: string
  source: string
  read: string
  /** The path of the picked value in the read's answer, not its label. */
  field: string
  op: WatchOp
  value?: number
  every: number
  enabled: boolean
}

/** A watch with how its last look went. */
export interface WatchView extends ValueWatch {
  checked_at?: string
  current?: number
  shown?: string
  crossed?: boolean
  problem?: string
}

export interface WatchesAnswer {
  enabled: boolean
  watches: WatchView[]
  /** The connector types that are enabled now; none means a watch has nowhere to send its message. */
  channels: string[]
  max: number
}

/** A watch the assistant proposed, as the chat keeps it: the checked watch, the number now as the owner reads it, the connectors a message would go to, whose chat it belongs to, and whether it was started. */
export interface WatchDraftCard {
  key: string
  conversationId: string
  workspace_id: string
  watch: ValueWatch
  now: string
  channels: string[]
  started?: boolean
}

/** The states of a script build the core reports (ADR-0152). */
export type ScriptBuildState = 'waiting' | 'building' | 'ready' | 'failed'

/** A script build as the core describes it. `code` and `result` are the builder's own words about the owner's data: shown as text only. */
export interface ScriptBuildView {
  id: string
  /** `widget` for a widget's build (ADR-0159); a script's build has none. */
  kind?: string
  state: ScriptBuildState
  failure?: string
  sentence?: string
  reason?: string
  fields?: string[]
  /** What happened to a script that crashed on the data: the error name and the model's own line of code, as text only. */
  detail?: string
  request: string
  /** What a running build is doing, how many characters the model has written in that stage, and how long since anything changed. */
  stage?: ScriptBuildStage
  chars?: number
  idle_seconds?: number
  /** 1, or 2 once the first script crashed and the model was asked again. */
  try?: number
  elapsed_seconds: number
  code?: string
  result?: unknown
  /** A ready build's result as its panel would draw it, drawn by the server with the panel's own code. */
  preview?: PieceView[]
}

export type ScriptBuildStage = 'waiting' | 'asking' | 'loading' | 'thinking' | 'writing' | 'testing' | 'fixing'

/** One MCP tool call of a script over calls (ADR-0156): its name is the key of its answer in the script's input; saving the script approves these arguments. */
export interface ScriptCall {
  name: string
  server: string
  tool: string
  args?: Record<string, unknown>
  fields: { label: string; path: string; unit?: string }[]
}

/** What a script reads: "mcp" a saved read of an MCP server, "mcp-calls" the MCP calls the assistant found; absent for an HTTP source. */
export type ScriptSourceKind = 'mcp' | 'mcp-calls'

/** A script the owner saved, as the Panels page lists it. */
export interface ScriptView {
  id: string
  title: string
  request: string
  source: string
  source_kind?: ScriptSourceKind
  read: string
  code: string
  calls?: ScriptCall[]
  /** The lists a panel on it offers, with the values the script puts in its calls (ADR-0162). */
  choices?: PanelChoice[]
  tool: string
  /** The owner switched it off: it runs nothing until switched on. */
  off?: boolean
  gone?: boolean
  last_run?: string
  problem?: string
  /** The titles of the saved panels that read it; none when the script is kept but nothing shows it. */
  panels?: string[]
  /** When this code was saved (a new script, or a build put in its place); absent for a script saved before dates were kept. */
  saved_at?: string
}

/** What a removal took: the scripts, and the panels that showed nothing else. */
export interface ScriptsRemoved {
  scripts: string[]
  panels: string[]
}

export interface ScriptsAnswer {
  enabled: boolean
  scripts: ScriptView[]
  max: number
}

/** A script build the assistant started, as the chat keeps it: which build to follow and what it was asked, whose chat it is, and whether it was added. */
export interface ScriptDraftCard {
  key: string
  conversationId: string
  workspace_id: string
  build: string
  /** The short name the assistant gave it, offered as the script's name; absent on a card from before it had one. */
  title?: string
  request: string
  source: string
  source_kind?: ScriptSourceKind
  read: string
  /** The exact MCP calls of a build over calls: pressing Add approves them, with the passphrase. */
  calls?: ScriptCall[]
  /** The lists that change those calls; pressing Add approves every value in them too. */
  choices?: PanelChoice[]
  added?: boolean
  /** The script's panel was put on Home from this card, so the card says so and offers nothing more. */
  placed?: boolean
  /** The id the script was saved under, so the card can tell when it was removed and add it back. */
  scriptId?: string
  /** When the card was offered (ms), so a "Change it" choice made earlier never reaches an older card. */
  offeredAt?: number
  /** The build replaced a saved script (its id kept) instead of adding a new one, so the card says so after a reload. */
  replaced?: boolean
}

/** The saved script the owner chose "Change it" on: the build card it leads to preselects replacing it. */
export interface ScriptTarget {
  id: string
  title: string
  source: string
  /** When the owner chose it: only a card offered after this can take it. */
  at: number
  /** The key of the card that took it; no other card does. */
  claimedBy?: string
}

/** An MCP read the assistant drafted, as the chat keeps it: the server and the exact call (tool and arguments) the owner would approve by saving, whose chat it belongs to, and whether it was saved. */
export interface McpReadDraftCard {
  key: string
  conversationId: string
  workspace_id: string
  server: string
  read: McpSavedRead
  saved?: boolean
}

/** One item a press changed, as the change ledger names it. */
export type ChangedItem = Pick<ChangeEntry, 'kind' | 'name'>
