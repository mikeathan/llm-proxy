import { describe, it, expect } from 'vitest'
import { runTokensCount, runTokensDetail, runTokensTotal } from '../../../utils/automation/runTokens'

describe('run tokens', () => {
  it('says nothing for a run whose provider reported none', () => {
    expect(runTokensTotal(undefined)).toBe('')
    expect(runTokensTotal({})).toBe('')
    expect(runTokensDetail(undefined)).toBe('')
    expect(runTokensDetail({ prompt: 0, completion: 0 })).toBe('')
  })

  it('gives a compact total for a list row', () => {
    expect(runTokensTotal({ prompt: 1500, completion: 100 })).toBe('1.6K tokens')
    expect(runTokensTotal({ prompt: 80, completion: 9 })).toBe('89 tokens')
  })

  it('gives the bare count for a table cell', () => {
    expect(runTokensCount({ prompt: 1500, completion: 100 })).toBe('1.6K')
    expect(runTokensCount({})).toBe('')
  })

  it('gives in, out and cached for the details', () => {
    expect(runTokensDetail({ prompt: 1500, completion: 100, cached: 900 })).toBe('1.5K in · 100 out · 900 cached')
    expect(runTokensDetail({ prompt: 1500, completion: 100 })).toBe('1.5K in · 100 out')
  })
})
