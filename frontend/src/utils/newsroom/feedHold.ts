import type { NewsroomDay, NewsroomEntry } from '../../types/newsroom'
import { dayEntries } from './dayEntries'

/** Marks entries read (or unread) in the days on screen, so the change shows before the server has answered. */
export function withRead(days: readonly NewsroomDay[], ids: ReadonlySet<number>, read: boolean): NewsroomDay[] {
  const flip = (e: NewsroomEntry): NewsroomEntry => (ids.has(e.id) && !!e.read !== read ? { ...e, read } : e)
  return days.map((d) => {
    const watches = d.watches.map((w) => {
      const [current, earlier] = [flip(w.current), w.earlier?.map(flip)]
      return { ...w, current, earlier, unread: [current, ...(earlier ?? [])].filter((e) => !e.read).length }
    })
    return { ...d, watches, unread: watches.reduce((n, w) => n + w.unread, 0) }
  })
}

/**
 * Puts the entries the owner has just opened back into an "Unread only" list that no longer holds them, so the row being read does not vanish under them. `held`
 * are the days as they were on screen, with the ids to keep; an entry the server still sends is left as the server has it.
 */
export function withHeld(days: readonly NewsroomDay[], before: readonly NewsroomDay[], held: ReadonlySet<number>): NewsroomDay[] {
  if (!held.size) return [...days]
  const have = new Set(days.flatMap(dayEntries).map((e) => e.id))
  const out = [...days]
  for (const day of before) {
    for (const w of day.watches) {
      const keep = [w.current, ...(w.earlier ?? [])].filter((e) => held.has(e.id) && !have.has(e.id))
      if (!keep.length) continue
      const at = out.findIndex((d) => d.day === day.day)
      const base = at >= 0 ? out[at]! : { ...day, updates: 0, unread: 0, watches: [] }
      const mine = { ...w, current: keep[0]!, earlier: keep.slice(1), updates: keep.length, unread: 0 }
      const next = { ...base, updates: base.updates + keep.length, watches: [...base.watches, mine] }
      if (at >= 0) out[at] = next
      else out.push(next)
    }
  }
  return out.sort((a, b) => b.day.localeCompare(a.day))
}
