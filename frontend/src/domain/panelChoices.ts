import type { PanelChoice, PanelDef, PanelPiece } from '../types/panels'

// The lists an owner picks from on a panel's card (ADR-0162). A saved piece holds the first option of a list in its arguments, and a list sets exactly
// the pieces that do; the server decides the same way (panels/choices.go).

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const isText = (v: unknown): v is string => typeof v === 'string'

/** The lists a stored or offered card carries; false for anything that is not one, so a card never hides a list it cannot draw. */
export function isChoices(v: unknown): v is PanelChoice[] {
  return Array.isArray(v) && v.every((c) => isRecord(c) && isText(c.name) && isText(c.label) && Array.isArray(c.options) && c.options.length > 0
    && c.options.every((o) => isRecord(o) && isText(o.label) && 'value' in o))
}

/** A value as one text whatever the order of its keys, to compare two or to show one. */
function canonical(v: unknown): string {
  return JSON.stringify(v, (_, x: unknown) => (isRecord(x) ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => (a < b ? -1 : 1))) : x)) ?? ''
}

const sets = (c: PanelChoice, piece: PanelPiece): boolean =>
  !!piece.args && c.name in piece.args && canonical(piece.args[c.name]) === canonical(c.options[0]?.value)

/** The panel without the lists no piece follows any more: a piece that was taken off may have been the last one its list changed. */
export function withoutUnusedChoices(panel: PanelDef): PanelDef {
  if (!panel.choices) return panel
  const choices = panel.choices.filter((c) => panel.pieces.some((p) => sets(c, p)))
  if (choices.length === panel.choices.length) return panel
  const { choices: _, ...rest } = panel
  return choices.length ? { ...rest, choices } : rest
}

/** The pieces as they are read with these options picked, so a watch on what the card shows watches that and not the first option's. */
export function pickedPieces(panel: PanelDef, at: readonly number[]): PanelPiece[] {
  const picked = (panel.choices ?? []).flatMap((c, i) => (at[i] && c.options[at[i]!] ? [{ c, value: c.options[at[i]!]!.value }] : []))
  if (!picked.length) return panel.pieces
  return panel.pieces.map((p) => picked.reduce((out, { c, value }) => (sets(c, p) ? { ...out, args: { ...out.args, [c.name]: value } } : out), p))
}

/** A list as the owner approves it: the argument it sets and every option with the exact value it sends, never cut. */
export function choiceLines(c: PanelChoice): { label: string; value: string }[] {
  return c.options.map((o) => ({ label: o.label, value: isText(o.value) ? o.value : JSON.stringify(o.value) }))
}
