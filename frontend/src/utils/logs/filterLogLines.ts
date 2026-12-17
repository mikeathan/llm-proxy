import type { LogLevel } from '../../types/logs'

const RANK: Record<LogLevel, number> = { DEBUG: 0, INFO: 1, WARN: 2, ERROR: 3 }
const TAG = /\[(DEBUG|INFO|WARN|ERROR)\]/

/**
 * A viewer-side level filter: lines tagged below `level` are hidden, and an untagged line (a stack or a wrapped
 * message) follows the entry above it. Lines before any entry stay. This never touches the server's own log level.
 */
export function filterLogLines(text: string, level: LogLevel): string {
  if (!text || level === 'DEBUG') return text
  const min = RANK[level]
  let show = true
  const kept: string[] = []
  for (const line of text.split('\n')) {
    const tag = TAG.exec(line)?.[1] as LogLevel | undefined
    if (tag) show = RANK[tag] >= min
    if (show) kept.push(line)
  }
  return kept.join('\n')
}
