import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { useChatGoal } from '../../../composables/assistant/useChatGoal'
import { AssistantService } from '../../../services/assistant/assistantService'
import { takeGoalSeed } from '../../../composables/reminders/goalHandoff'

describe('useChatGoal', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('hands what the chat started from to the page and opens it with the key, once', async () => {
    vi.spyOn(AssistantService, 'draftGoal').mockResolvedValue({ workspace: 'ws', outcome: 'find me a flat' })
    const open = vi.fn()
    const { start, drafting } = useChatGoal(ref('ws'), ref('conv_1'), open, vi.fn())
    await start()
    expect(drafting.value).toBe(false)
    const key = open.mock.calls[0][0]
    expect(takeGoalSeed(key)).toEqual({ workspace: 'ws', outcome: 'find me a flat' })
    expect(takeGoalSeed(key)).toBeUndefined()
  })

  it('does nothing without a saved chat', async () => {
    const spy = vi.spyOn(AssistantService, 'draftGoal')
    await useChatGoal(ref('ws'), ref(null), vi.fn(), vi.fn()).start()
    expect(spy).not.toHaveBeenCalled()
  })

  it('reports the backend sentence on a failure and opens nothing', async () => {
    vi.spyOn(AssistantService, 'draftGoal').mockRejectedValue(new Error('This chat has nothing to start a goal from.'))
    const open = vi.fn()
    const fail = vi.fn()
    await useChatGoal(ref('ws'), ref('conv_1'), open, fail).start()
    expect(fail).toHaveBeenCalledWith('This chat has nothing to start a goal from.')
    expect(open).not.toHaveBeenCalled()
  })

  it('ignores unknown keys', () => {
    expect(takeGoalSeed(undefined)).toBeUndefined()
    expect(takeGoalSeed('')).toBeUndefined()
    expect(takeGoalSeed(['x'])).toBeUndefined()
  })
})
