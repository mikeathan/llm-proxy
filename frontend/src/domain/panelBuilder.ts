import { SOURCE_TOOL_PREFIX } from '../constants/panels'
import { unitOf } from './answerExplorer'
import { labelOf } from './sources'
import type { AnswerColumnPick, HttpSource, PanelDef, PanelHealth, PanelOffer, PanelPiece, PanelView, PieceOrigin } from '../types/panels'

// The Panels page and the panel builder (plan panels-redesign-and-read-explorer, F3 and F4; ADR-0147). A piece the builder makes reads the
// source's answer itself (`answer...`), so it never depends on the values a read picks or on their order.

/** The arguments a source piece calls its tool with: the read's name. Another tool's piece calls it with none. */
const argsOf = (read: string): Pick<PanelPiece, 'args'> => (read ? { args: { read } } : {})

/** The piece a picked value becomes: a number, a status for a yes/no, a text for anything else. */
export function pieceOf(tool: string, read: string, path: string, value: unknown): PanelPiece {
  const kind = typeof value === 'number' ? 'number' : typeof value === 'boolean' ? 'status' : 'text'
  const unit = kind === 'number' ? unitOf(path) : ''
  return { kind, title: labelOf(path), tool, ...argsOf(read), path, ...(unit ? { unit } : {}) }
}

/** The piece a column of a table becomes: a chart of it by another column, or a list of it. */
export function columnPiece(tool: string, read: string, pick: AnswerColumnPick): PanelPiece {
  const base = { title: labelOf(pick.column), tool, ...argsOf(read), path: pick.list }
  if (pick.as === 'chart') return { kind: 'chart', ...base, ...(pick.x ? { x: pick.x } : {}), value: pick.column }
  return { kind: 'list', ...base, label: pick.x ?? pick.column, value: pick.column }
}

/** What the Panels page offers to add: each source's ready panels, then each read that picks nothing and no ready panel covers. */
export function offersOf(sources: readonly HttpSource[]): PanelOffer[] {
  const on = sources.filter((s) => s.enabled)
  const ready: PanelOffer[] = on.flatMap((s) => (s.templates ?? []).map((template) => ({ kind: 'ready' as const, key: `${s.name}/${template.id}`, source: s.name, template })))
  const unpicked: PanelOffer[] = on.flatMap((s) =>
    s.reads.filter((r) => !r.fields?.length).map((r) => ({ kind: 'unpicked' as const, key: `${s.name}/${r.name}`, source: s.name, read: r.name })),
  )
  return [...ready, ...unpicked]
}

/** The source of a tool's name, or '' when it is not a source's tool. */
export const sourceOfTool = (tool: string): string => (tool.startsWith(SOURCE_TOOL_PREFIX) ? tool.slice(SOURCE_TOOL_PREFIX.length) : '')

/** The source reads and tools a panel reads, once each, in the order of its pieces. */
export function originsOf(panel: PanelDef): PieceOrigin[] {
  const out: PieceOrigin[] = []
  for (const p of panel.pieces) {
    const source = sourceOfTool(p.tool)
    const read = typeof p.args?.read === 'string' ? p.args.read : ''
    const label = source ? (read ? `${source} · ${read}` : source) : p.tool
    if (!out.some((o) => o.label === label)) out.push({ tool: p.tool, label })
  }
  return out
}

/** How a panel stands: failing when a piece shows a problem with no reading kept, kept when one shows an older reading, else ok. */
export function panelHealth(view: PanelView | null): PanelHealth {
  if (!view) return 'loading'
  if (view.pieces.some((p) => p.problem && !p.kept)) return 'failing'
  if (view.pieces.some((p) => p.kept)) return 'kept'
  return 'ok'
}

/** How often a panel refreshes when nothing says otherwise: the server's own default (panels.DefaultEvery). */
export const DEFAULT_PANEL_EVERY = 60

/** A new, empty panel as the builder starts it. */
export const blankPanel = (): PanelDef => ({ id: '', title: '', every: DEFAULT_PANEL_EVERY, pieces: [] })
