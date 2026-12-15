import type { DropColumnRect, DropTarget } from '../types/dashboard'

// Where a card dragged to the point (x, y) would land. Pure, so the rule is tested without a screen (happy-dom does no layout); the grid only measures the
// columns and the cards in them.
//
// The column is the one the pointer is inside (the columns of a section share a row, sections stack, and the gaps between them count to the nearest one).
// Inside it, the card goes before the first card whose middle is below the pointer, and after the last card when the pointer is below every middle. So the
// one insertion line always means exactly where the card will go.

const distance = (v: number, lo: number, hi: number): number => (v < lo ? lo - v : v > hi ? v - hi : 0)

export function dropTarget(columns: readonly DropColumnRect[], x: number, y: number): DropTarget | null {
  let best: DropColumnRect | null = null
  let bestScore = Infinity
  for (const c of columns) {
    // Sideways counts double: a pointer in a gap between two sections belongs to the section it is nearer, but never to a column of another row's width.
    const score = distance(y, c.top, c.bottom) + distance(x, c.left, c.right) * 2
    if (score < bestScore) {
      best = c
      bestScore = score
    }
  }
  if (!best) return null
  const next = best.cards.find((card) => y < (card.top + card.bottom) / 2)
  return { section: best.section, column: best.column, before: next ? next.id : null }
}

/** True when dropping at `target` leaves the card exactly where it is (its own column, and the card it already stands before). */
export function isSamePlace(target: DropTarget, current: { section: string; column: number; next: string | null }): boolean {
  return target.section === current.section && target.column === current.column && target.before === current.next
}
