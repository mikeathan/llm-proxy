/** An HTTP source and a dashboard panel, as the Agents stack keeps them (plan sources-and-panels). */

export type SourceAuthKind = 'none' | 'bearer' | 'header'

export interface SourceField {
  label: string
  path: string
  unit?: string
}

/** One saved source as the server shows it: never the sign-in value. */
export interface HttpSource {
  name: string
  about?: string
  url: string
  host: string
  enabled: boolean
  auth_kind: SourceAuthKind
  auth_header?: string
  has_secret: boolean
  fields: SourceField[]
  tool: string
}

export interface SourcesAnswer {
  enabled: boolean
  sources: HttpSource[]
}

/** What a form sends. `secret` is sent only when typed; leaving it out keeps the stored one. */
export interface SourceBody {
  name: string
  about?: string
  url?: string
  enabled?: boolean
  auth_kind?: SourceAuthKind
  auth_header?: string
  secret?: string
  fields?: SourceField[]
}

export interface SourceValue {
  label: string
  value: unknown
  unit?: string
  missing?: boolean
}

export interface SourceTestAnswer {
  ok: boolean
  problem?: string
  values?: SourceValue[]
  sample?: string
}

export type PieceKind = 'number' | 'status' | 'text' | 'list' | 'table' | 'chart'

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
}

export interface PanelDef {
  id: string
  title: string
  every?: number
  pieces: PanelPiece[]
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
  unit?: string
  ok?: boolean
  items?: PanelItem[]
  columns?: string[]
  rows?: string[][]
  points?: PanelPoint[]
  more?: number
  problem?: string
}

export interface PanelView {
  id: string
  title: string
  every: number
  fetched_at: string
  pieces: PieceView[]
}

/** A card a stack's tool asked the chat to show (the tool_card event). */
export interface ToolCardPayload {
  kind: string
  data: unknown
  workspace_id: string
}

/** A panel the assistant proposed, as the chat keeps it: the checked panel, whose chat it belongs to, and whether it was added. */
export interface PanelDraftCard {
  key: string
  conversationId: string
  workspace_id: string
  panel: PanelDef
  added?: boolean
}

/** What the source form edits. The key is typed only to set or change it. */
export interface SourceForm {
  name: string
  about: string
  url: string
  auth_kind: SourceAuthKind
  auth_header: string
  secret: string
  fields: SourceField[]
}

/** Where a dashboard panel card is: reading, showing, its panel gone, or a read that failed. */
export type PanelState = 'loading' | 'ready' | 'removed' | 'failed'

/** What a proposed panel's card is doing. */
export type PanelDraftState = 'idle' | 'previewing' | 'adding' | 'added'
