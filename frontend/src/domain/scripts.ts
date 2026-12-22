import type { ScriptView } from '../types/agentHousekeeping'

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
