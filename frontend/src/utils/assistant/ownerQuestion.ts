import type { OwnerQuestion, Turn } from '../../types/message'

// A turn the assistant ended with a question (its ask_owner tool). The backend checks the question and writes it as the turn's answer:
// one line, a blank line, then one "- " line per choice (ownerQuestion.text in backend/internal/core/assistant/owner_question.go).
const ASK_TOOL = 'ask_owner'
const FIRST_CHOICE = '\n\n- '
const NEXT_CHOICE = '\n- '

/** The question a turn ended with, or null: the tool must have run, so an ordinary answer that happens to end in a list is never one. */
export function ownerQuestionOf(turn: Pick<Turn, 'segments' | 'finalAnswer'>): OwnerQuestion | null {
  if (!turn.segments.some((s) => s.kind === 'tool_call' && s.name === ASK_TOOL && s.status === 'success')) return null
  const at = turn.finalAnswer.indexOf(FIRST_CHOICE)
  if (at <= 0) return null
  const question = turn.finalAnswer.slice(0, at)
  const choices = turn.finalAnswer.slice(at + FIRST_CHOICE.length).split(NEXT_CHOICE)
  const oneLineEach = [question, ...choices].every((line) => line.trim() && !line.includes('\n'))
  return oneLineEach && choices.length > 1 ? { question, choices } : null
}
