import type { BriefIssue, BriefMinuteLine, BriefStory } from '../../types/newsroom'
import { MINUTE_LABELS, minuteDayWords } from '../../constants/newsroom'

/** Every story of a brief once: the top stories, then the sections. */
function allStories(issue: BriefIssue): BriefStory[] {
  const seen = new Set<number>()
  return [...(issue.top ?? []), ...issue.sections.flatMap((s) => s.stories)].filter((s) => !seen.has(s.pool_id) && seen.add(s.pool_id))
}

/** The anchor of a story in the reader; the cards link to the same one. */
export const storyAnchor = (id: number): string => `brief-story-${id}`

/**
 * "In one minute": the brief in at most three lines, put together by rule from what the brief already holds, so no model writes it and it cannot say
 * something the brief does not: the top story, what changed since the last brief and what is next in the owner's day. Fewer than two lines
 * are not a summary, so none is made. The weather is not among them: its box comes right after and opens with the same sentence.
 */
export function minuteLines(issue: BriefIssue): BriefMinuteLine[] {
  const out: BriefMinuteLine[] = []
  const stories = allStories(issue)
  const top = stories[0]
  if (top) out.push({ key: 'top', label: MINUTE_LABELS.top, text: top.headline, to: `#${storyAnchor(top.pool_id)}` })
  const changed = stories.find((s) => s.update && s.pool_id !== top?.pool_id)
  if (changed) out.push({ key: 'changed', label: MINUTE_LABELS.changed, text: changed.headline, to: `#${storyAnchor(changed.pool_id)}` })
  const next = issue.day?.items[0]
  if (next) out.push({ key: 'day', label: issue.day?.tomorrow ? MINUTE_LABELS.tomorrow : MINUTE_LABELS.day, text: minuteDayWords(next.clock, next.title, issue.day!.items.length - 1), to: '#brief-day' })
  return out.length > 1 ? out : []
}
