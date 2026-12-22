import { describe, expect, it } from 'vitest'
import { suggestJob } from '../../../utils/assistant/jobSuggestion'

describe('suggestJob', () => {
  it('offers the command for the thing a typed request asks to build', () => {
    expect(suggestJob('Build a script over the list read of nodeherder that sums the readings')).toBe('script')
    expect(suggestJob('make a panel with the garden temperature')).toBe('panel')
    expect(suggestJob("Build a widget: a round gauge of this computer's memory and CPU use")).toBe('widget')
    expect(suggestJob('create a watch on the attic sensor')).toBe('create')
  })

  it('offers nothing for a command, a short line or a message that builds nothing', () => {
    expect(suggestJob('/script sum the readings')).toBeNull()
    expect(suggestJob('make a script')).toBeNull()
    expect(suggestJob('what is the weather like and is it a good day to build a shed')).toBeNull()
    expect(suggestJob('explain what a script is, please')).toBeNull()
    expect(suggestJob('')).toBeNull()
  })
})
