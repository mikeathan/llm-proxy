import { SOURCE_CATEGORIES, SOURCE_TOOL_PREFIX, panelAutoTitle } from '../constants/panels'
import { WIDGET_CHIP } from '../constants/widgets'
import { unitOf } from './answerExplorer'
import { categoryOf, labelOf } from './sources'
import type { AnswerColumnPick, HttpSource, PanelDef, PanelHealth, PanelPiece, PanelSourceRow, PanelsFilter, PanelView, PieceOrigin, SourceCategory } from '../types/panels'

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

const CATEGORY_ORDER: readonly SourceCategory[] = SOURCE_CATEGORIES.map((c) => c.id)
const byCategory = (a: SourceCategory, b: SourceCategory) => CATEGORY_ORDER.indexOf(a) - CATEGORY_ORDER.indexOf(b)

/** Where the Panels page starts a panel: one row per source that is on, by category then name, never one per read (the builder lists those). */
export function sourceRowsOf(sources: readonly HttpSource[]): PanelSourceRow[] {
  return sources
    .filter((s) => s.enabled)
    .map((s) => ({ name: s.name, category: categoryOf(s), reads: s.reads.length, templates: s.templates ?? [] }))
    .sort((a, b) => byCategory(a.category, b.category) || a.name.localeCompare(b.name))
}

/** The categories of the sources a panel reads, in the fixed order; a piece of a tool that is not a source is Other. A widget with no readings has none: it has its own chip. */
export function categoriesOfPanel(panel: PanelDef, sources: readonly HttpSource[]): SourceCategory[] {
  const found = new Set<SourceCategory>()
  for (const p of panel.pieces) {
    const source = sources.find((s) => s.name === sourceOfTool(p.tool))
    found.add(source ? categoryOf(source) : 'other')
  }
  return CATEGORY_ORDER.filter((c) => found.has(c))
}

/** The category chips the page offers: each category that has a source row or a panel, in the fixed order. */
export function chipsOf(rows: readonly PanelSourceRow[], panels: readonly PanelDef[], sources: readonly HttpSource[]): SourceCategory[] {
  const found = new Set<SourceCategory>([...rows.map((r) => r.category), ...panels.flatMap((p) => categoriesOfPanel(p, sources))])
  return CATEGORY_ORDER.filter((c) => found.has(c))
}

const has = (text: string, query: string) => text.toLowerCase().includes(query)

/** Whether a panel shows under a chip and a search: by its category, then by its title or what it reads. */
export function matchesPanel(panel: PanelDef, sources: readonly HttpSource[], filter: PanelsFilter, query: string): boolean {
  if (filter === 'widgets' ? !panel.widget : filter !== 'all' && !categoriesOfPanel(panel, sources).includes(filter)) return false
  const q = query.trim().toLowerCase()
  return !q || has(panel.title, q) || originsOf(panel).some((o) => has(o.label, q))
}

/** Whether a source row shows under a chip and a search: by its category, then by its name or the title of a ready panel. */
export function matchesSourceRow(row: PanelSourceRow, filter: PanelsFilter, query: string): boolean {
  if (filter !== 'all' && row.category !== filter) return false
  const q = query.trim().toLowerCase()
  return !q || has(row.name, q) || row.templates.some((t) => has(t.title, q))
}

/** A ready panel's title as its source's row says it: `movies`, not `jellyfin movies`. */
export const shortTemplateTitle = (source: string, title: string): string => (title.startsWith(`${source} `) ? title.slice(source.length + 1) : title)

const readOf = (p: PanelPiece): string => (typeof p.args?.read === 'string' ? p.args.read : '')

/** How many pieces each read of one tool gives, so the builder's read list can say "2 picked". */
export function readCounts(pieces: readonly PanelPiece[], tool: string): Record<string, number> {
  const out: Record<string, number> = {}
  for (const p of pieces) if (p.tool === tool && readOf(p)) out[readOf(p)] = (out[readOf(p)] ?? 0) + 1
  return out
}

/** The title a panel takes from what it reads while the owner has typed none: `garmin today`, `garmin`, `garmin and weather`. */
export function autoTitleOf(pieces: readonly PanelPiece[]): string {
  const names = [...new Set(pieces.map((p) => sourceOfTool(p.tool) || p.tool))]
  const reads = new Set(pieces.map(readOf))
  return panelAutoTitle(names, names.length === 1 && reads.size === 1 ? [...reads][0]! : '')
}

/** Where one piece reads from, as a chip says it: `garmin · sleep`, or the tool. */
export function originLabel(p: PanelPiece): string {
  const source = sourceOfTool(p.tool)
  const read = readOf(p)
  return source ? (read ? `${source} · ${read}` : source) : p.tool
}

/** The source of a tool's name, or '' when it is not a source's tool. */
export const sourceOfTool = (tool: string): string => (tool.startsWith(SOURCE_TOOL_PREFIX) ? tool.slice(SOURCE_TOOL_PREFIX.length) : '')

/** The source reads and tools a panel reads, once each, in the order of its pieces. */
export function originsOf(panel: PanelDef): PieceOrigin[] {
  const out: PieceOrigin[] = []
  if (panel.widget) out.push({ tool: '', label: WIDGET_CHIP })
  for (const p of panel.pieces) {
    const label = originLabel(p)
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
