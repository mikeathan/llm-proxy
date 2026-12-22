// A typed message that asks for something to be built is offered the slash command that gives the chat the building tools in full (ADR-0157). It is
// a suggestion only: it reads the words, adds nothing to the message and never starts a job by itself, so a wrong guess costs one ignored line.
const BUILD_VERB = /\b(build|make|create|set up|draft|add)\b/i
const KINDS: { job: string; word: RegExp }[] = [
  { job: 'script', word: /\bscripts?\b/i },
  { job: 'widget', word: /\bwidgets?\b/i },
  { job: 'panel', word: /\b(panels?|dashboard card)\b/i },
  { job: 'create', word: /\b(boards?|watch(?:es)?|sources?)\b/i },
]

/** The job a typed message seems to ask for, or null: not for a message already a command, or too short to be a request. */
export function suggestJob(text: string): string | null {
  const t = text.trim()
  if (!t || t.startsWith('/') || t.length < 20 || !BUILD_VERB.test(t)) return null
  return KINDS.find((k) => k.word.test(t))?.job ?? null
}
