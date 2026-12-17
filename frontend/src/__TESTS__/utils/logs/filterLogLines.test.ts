import { describe, it, expect } from 'vitest'
import { filterLogLines } from '../../../utils/logs/filterLogLines'

const LOG = [
  '2026-12-17T10:00:00Z [DEBUG] probing',
  '2026-12-17T10:00:01Z [INFO] started',
  'continuation of the info line',
  '2026-12-17T10:00:02Z [WARN] slow',
  '2026-12-17T10:00:03Z [ERROR] failed',
  'stack line',
].join('\n')

describe('filterLogLines', () => {
  it('returns the text untouched when the level is DEBUG', () => {
    expect(filterLogLines(LOG, 'DEBUG')).toBe(LOG)
  })

  it('hides lines below the level, keeping continuation lines with their entry', () => {
    expect(filterLogLines(LOG, 'WARN')).toBe(['2026-12-17T10:00:02Z [WARN] slow', '2026-12-17T10:00:03Z [ERROR] failed', 'stack line'].join('\n'))
    expect(filterLogLines(LOG, 'INFO').split('\n')).toHaveLength(5)
  })

  it('keeps untagged lines that precede any entry', () => {
    expect(filterLogLines('llama-server args [-m x]\n[INFO] up', 'ERROR')).toBe('llama-server args [-m x]')
  })
})
