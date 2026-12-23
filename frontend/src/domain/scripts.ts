import type { ScriptsFilter, ScriptStanding, ScriptView } from '../types/agentHousekeeping'

// What the Scripts page decides about the owner's saved scripts, as plain functions.

/** Newest code first. A script saved before dates were kept has none: those come last, the later saved first, as the service lists them in the order they were added. */
export function newestFirst(list: readonly ScriptView[]): ScriptView[] {
  return list
    .map((script, at) => ({ script, at, saved: Date.parse(script.saved_at ?? '') || 0 }))
    .sort((a, b) => b.saved - a.saved || b.at - a.at)
    .map((x) => x.script)
}

/** The question before several scripts go in one press. It names the panels that show them, because one that shows nothing else goes too. */
export function removeScriptsQuestion(list: readonly ScriptView[]): { title: string; message: string; confirmText: string } {
  const panels = [...new Set(list.flatMap((s) => s.panels ?? []))]
  const words = list.length === 1 ? `the script ${list[0]!.title}` : `${list.length} scripts`
  return {
    title: `Remove ${words}?`,
    message: panels.length ? `They are shown by ${panels.join(', ')}. A panel that shows only what you remove goes too.` : 'No panel shows them.',
    confirmText: 'Remove',
  }
}

/** What the notice says once they are gone. */
export const removedWords = (list: readonly ScriptView[]): string =>
  `Removed ${list.length === 1 ? `the script ${list[0]!.title}` : `${list.length} scripts`}, and the panels that showed only ${list.length === 1 ? 'it' : 'them'}.`

/** How a script stands, the reason it cannot run before how its last run went. */
export function scriptStanding(s: ScriptView): ScriptStanding {
  if (s.off) return 'off'
  if (s.gone) return 'gone'
  if (s.problem) return 'failing'
  return s.last_run ? 'ok' : 'idle'
}

/** Why a script has nothing to read, by the kind of thing it reads. */
export function goneWords(s: ScriptView): string {
  if (s.source_kind === 'mcp-calls') return 'Something it reads is gone, off or not set to Allow.'
  return s.source_kind === 'mcp' ? 'Its server is off, not set to Allow, or its read is gone.' : 'Its source is gone or switched off.'
}

/** What a script reads, as its row says it. */
export function scriptReads(s: ScriptView): string {
  const kind = s.source_kind === 'mcp' ? ' (MCP)' : s.source_kind === 'mcp-calls' ? ' (calls)' : ''
  return `${[s.source, s.read].filter(Boolean).join(' · ')}${kind}`
}

export function inScriptsFilter(s: ScriptView, filter: ScriptsFilter): boolean {
  const standing = scriptStanding(s)
  return filter === 'all' || (filter === 'unused' ? !s.panels?.length : filter === 'off' ? standing === 'off' : standing === 'failing' || standing === 'gone')
}

/** Whether a script holds what the owner typed, in its name, its request, what it reads or a panel that shows it. */
export function matchesScript(s: ScriptView, query: string): boolean {
  const q = query.trim().toLowerCase()
  return !q || [s.title, s.request, scriptReads(s), ...(s.panels ?? [])].some((x) => x.toLowerCase().includes(q))
}
