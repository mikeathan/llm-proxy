// Centralized mapping of user-facing UI copy / description strings.
//
// RULE: UI text that varies by state (phase, status, …) is defined here and
// referenced by name — never inline in templates or composables. This keeps a
// single source of truth for copy so wording, casing and punctuation stay
// consistent and searchable. (Symbols/emojis live in constants/icons.ts.)
import type { HelperProgress, SubagentRun } from '../types/assistant'
import type { HelpersProblem } from '../types/helpers'
import type { InsetPhase } from '../types/inset'
import { formatElapsedSeconds } from '../utils/format/time'
import { formatTokenCount } from '../utils/format/units'

// The composer's "Use helpers" row (RunSettings). The model is named because helpers run on a cloud model: what the
// assistant writes into each task goes there, and nothing else from this machine.
export const HELPERS_FIELD_LABEL = 'Helpers'
// The composer's 3D scene chip (ADR-0129): while on, each message teaches the assistant the scene extras (labels, groups, paths, charts, builders).
export const SCENE_CHIP_LABEL = '3D scene'
export const SCENE_CHIP_TITLE = 'Teach the assistant the 3D scene extras (labels, groups, paths, charts) for this chat'
export const SCENE_FIELD_LABEL = '3D scenes'
export const SCENE_TOGGLE_LABEL = 'Teach the scene extras in this chat'
export const SCENE_FIELD_HINT = 'Usual scenes need nothing. This adds a few lines to each message so the assistant can use labels, groups, paths, charts and shapes made from outlines.'
export const HELPERS_TOGGLE_LABEL = 'Use helpers for this chat'
export const HELPERS_ON_SUFFIX = 'helpers'
export function helpersHint(model: string): string {
  return `Splits the question into parts and hands each to a helper on ${model}, which searches the web in parallel. Only what your assistant writes into the tasks leaves this machine.`
}
// The row's help text and its link to Models › Routing, by what is wrong with the helper model (or nothing: it can run).
// A model removed from the models is told apart from one that is not a cloud model, so the fix named is the right one.
export function helpersHelp(problem: HelpersProblem, model: string): { hint: string; link: string } {
  switch (problem) {
    case 'missing': return { hint: `The Helper model ${model} is no longer in your models.`, link: 'Pick another in Models › Routing' }
    case 'not_cloud': return { hint: `The Helper model ${model} is not a cloud model, so it cannot run helpers.`, link: 'Pick a cloud model in Models › Routing' }
    case 'unset': return { hint: 'Helpers run on a cloud model, and none is chosen yet.', link: 'Pick a Helper model in Models › Routing' }
    default: return { hint: helpersHint(model), link: 'Change the Helper model in Models › Routing' }
  }
}
export const HELPER_MODEL_UNAVAILABLE_SUFFIX = ' (not available)'

// HELPER_STATUS_LABEL says how a delegated helper stands when it has no step to show (ToolCallSegment).
export const HELPER_STATUS_LABEL: Record<HelperProgress['status'], string> = {
  running: 'Starting',
  done: 'Done',
  busy: 'Not run: every helper slot was busy',
  refused: 'Not run',
  failed: 'Failed',
  stopped: 'Stopped',
}

// activityLabel is the one-line summary above an assistant answer
// (ChatBubble): what a live run is doing, or what a finished one did. `steps`
// counts tool calls; `seconds` is the measured run time — live, or from the
// turn's stored run record — and 0 when there is none (older sessions); never
// guessed.
const ACTIVITY_SEPARATOR = ' · '
const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

// A finished turn names what it did (`summary`, from summarizeSteps) rather than counting steps; a failed one says so.
export function activityLabel(phase: InsetPhase, steps: number, seconds: number, finished: { summary?: string; failed?: boolean } = {}): string {
  switch (phase) {
    case 'thinking':   return 'Thinking'
    case 'working':    return `Working${ACTIVITY_SEPARATOR}${plural(steps, 'step')}`
    case 'generating': return 'Writing the answer'
    default: {
      const time = seconds > 0 ? formatElapsedSeconds(seconds) : ''
      if (finished.failed) return time ? `Failed after ${time}` : 'Failed'
      if (finished.summary) return [finished.summary, time].filter(Boolean).join(ACTIVITY_SEPARATOR)
      const parts = [time ? `Worked ${time}` : '', steps > 0 ? plural(steps, 'step') : ''].filter(Boolean)
      return parts.length ? parts.join(ACTIVITY_SEPARATOR) : 'Reasoning'
    }
  }
}

// summarizeSteps turns a finished turn's tool steps (their past-tense verbs, in order) into one phrase for the activity
// line: "Searched the web, read a web page", a repeated step counted ("Searched the web (3)"), and at most two named
// before "+N more".
const SUMMARY_NAMED_STEPS = 2
export function summarizeSteps(verbs: string[]): string {
  const counts = new Map<string, number>()
  for (const verb of verbs) counts.set(verb, (counts.get(verb) ?? 0) + 1)
  const named = [...counts].slice(0, SUMMARY_NAMED_STEPS).map(([verb, n], i) => {
    const phrase = i === 0 ? verb : verb.charAt(0).toLowerCase() + verb.slice(1)
    return n > 1 ? `${phrase} (${n})` : phrase
  })
  const rest = counts.size - SUMMARY_NAMED_STEPS
  return named.join(', ') + (rest > 0 ? ` +${rest} more` : '')
}

// The tokens a turn used, as the provider reported them: what it generated
// in the text, with the prompt tokens it processed (the context, re-counted on
// every call of an agent loop) in the tooltip.
export function tokenUsageLabel(promptTokens: number, completionTokens: number): { text: string; title: string } {
  const generated = `${formatTokenCount(completionTokens)} tokens`
  return { text: generated, title: `${generated} generated · ${formatTokenCount(promptTokens)} prompt tokens processed` }
}

// The helpers (delegated sub-agents) a turn used: counted in the footer, with each one's model, outcome and tokens in
// the tooltip — they are not in the turn's own token count.
const HELPERS_TITLE_SEPARATOR = '\n'
export function helpersLabel(runs: SubagentRun[]): { text: string; title: string } {
  const lines = runs.map((r) => {
    const who = r.model ? `${r.agent} on ${r.model}` : r.agent
    const tokens = r.completion_tokens ? ` · ${tokenUsageLabel(r.prompt_tokens ?? 0, r.completion_tokens).title}` : ''
    return `${who}: ${r.status}${tokens}`
  })
  return { text: plural(runs.length, 'helper'), title: lines.join(HELPERS_TITLE_SEPARATOR) }
}

// Upstream-retry notice copy — event-driven, surfaced as an inline notice
// while a transient upstream failure is being retried.
export const UPSTREAM_RETRYING_TEMPLATE = 'Upstream retrying ({attempt}/{max}) — {reason}'
export const STUCK_RESTART_NOTICE = 'The model got stuck thinking — trying again'
export const MODEL_STARTING_NOTICE = 'Model is starting — waiting for it to become ready'
// A remote proxy refused to serve this request because a run is using the model
// it would have to stop. Not a fault: the run is protected on purpose.
export const MODEL_BUSY_NOTICE = 'Model in use by a running job — this request was not served'
// Wait / Cancel prompt shown while the client waits for a busy local model to
// free up. The backend keeps waiting until the user cancels (or the run ends).
export const MODEL_BUSY_DIALOG_TITLE = 'Local model is busy'
export const MODEL_BUSY_DIALOG_MESSAGE =
  'The local model is serving another run. This request is waiting for it to free up.'
export const MODEL_BUSY_WAIT_LABEL = 'Wait'
export const MODEL_BUSY_CANCEL_LABEL = 'Cancel'
export const TRANSPORT_ERROR_LABEL = 'transport error'

/** The tools an automation's runs are limited to, on the draft card and in the automation form's review. */
export const MAY_USE_LABEL = 'May use'

// Settings · Agents (an agent is a prompt profile; the server calls it a profile).
export const AGENT_LABEL = 'Agent'
export const AGENT_FOR_NEW_CHATS_LABEL = 'Agent for new chats'
export const AGENT_DISCARD_PROMPT = {
  title: 'Discard your changes?',
  message: 'This agent has edits that are not saved.',
  type: 'warning',
  confirmText: 'Discard',
} as const
export function agentSavedToast(name: string): string {
  return `Saved ${name}`
}
// What deleting says it does: who still lists the agent as a helper (they skip it from now on), and that deleting a
// user's file over a built-in brings the built-in back.
export function agentDeletePrompt(agent: { name: string; replaces_builtin: boolean; delegating_to: string[] }, all: { id: string; name: string }[]) {
  const namedBy = agent.delegating_to.map((id) => all.find((p) => p.id === id)?.name ?? id)
  const parts = [agent.replaces_builtin ? 'The built-in agent with this id comes back.' : 'This cannot be undone.']
  if (namedBy.length > 0) parts.push(`${namedBy.join(', ')} ${namedBy.length === 1 ? 'lists' : 'list'} it as a helper and will stop using it.`)
  return { title: `Delete ${agent.name}?`, message: parts.join(' '), type: 'warning', confirmText: agent.replaces_builtin ? 'Restore built-in' : 'Delete' } as const
}

/** What each network access choice of an automation means, for the form, its review and the playbook library. */
export const NETWORK_GRANT_LABEL: Record<string, string> = {
  '': 'Inherit workspace settings',
  none: 'No network',
  lan: 'Local network only',
  internet_only: 'Internet only',
  internet: 'Local network + Internet',
}

// The expander under a switch: the one-line hint stays visible, the longer explanation opens under this.
export const MORE_ABOUT_THIS = 'More about this'

// Automation form switches: one short sentence stays visible, the rest opens under "More about this".
export const AUTOMATION_JOURNAL_HINT = 'The run keeps its own notes between runs.'
export const AUTOMATION_JOURNAL_DETAILS = 'The run reads its own notes from earlier runs and rewrites them before it finishes: queries that surfaced new items, sources to skip, topics already covered. You can read or clear the journal on the automation\'s page.'
export const AUTOMATION_SKIP_BUSY_HINT = 'Skips a run when the model is in use.'
export const AUTOMATION_SKIP_BUSY_DETAILS = 'If a chat or another run is using the model when this fires, skip it and wait for the next one. Manual runs always wait their turn. The workspace Heartbeat does this on its own.'
