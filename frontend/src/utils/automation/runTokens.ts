import { formatTokenCount } from '../format/units'
import type { RunTokens } from '../../types/dispatcher'

// The tokens a run's provider reported (models.RunTokens). Nothing is shown for a run that reported none: no estimate is ever drawn in its place.

/** "1.6K", the total of prompt and completion tokens, or "" when none were reported (a table column's cell). */
export function runTokensCount(tokens: RunTokens | undefined): string {
  const total = (tokens?.prompt ?? 0) + (tokens?.completion ?? 0)
  return total > 0 ? formatTokenCount(total) : ''
}

/** "1.6K tokens" for a list row, or "" when none were reported. */
export function runTokensTotal(tokens: RunTokens | undefined): string {
  const count = runTokensCount(tokens)
  return count ? `${count} tokens` : ''
}

/** "1.5K in · 100 out · 900 cached" for the run's details, or "" when none were reported. */
export function runTokensDetail(tokens: RunTokens | undefined): string {
  if (!tokens || (tokens.prompt ?? 0) + (tokens.completion ?? 0) <= 0) return ''
  const parts = [`${formatTokenCount(tokens.prompt ?? 0)} in`, `${formatTokenCount(tokens.completion ?? 0)} out`]
  if (tokens.cached) parts.push(`${formatTokenCount(tokens.cached)} cached`)
  return parts.join(' · ')
}
