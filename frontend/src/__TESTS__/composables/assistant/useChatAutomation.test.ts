import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { useChatAutomation } from '../../../composables/assistant/useChatAutomation'
import { AssistantService } from '../../../services/assistant/assistantService'
import { takeDraft } from '../../../composables/assistant/useDraftHandoff'

const response = { name: 'prices', task_file_path: 'prices.md', task_content: 'Goal', allowed_tools: ['fetch_url'], network_grant: '', suggested_trigger: 'daily' as const, warnings: [] }

describe('useChatAutomation', () => {
  beforeEach(() => vi.restoreAllMocks())

  it('hands the draft to the form and reports the key', async () => {
    vi.spyOn(AssistantService, 'draftAutomation').mockResolvedValue(response)
    const open = vi.fn()
    const { start, drafting } = useChatAutomation(ref('ws'), ref('conv_1'), open, vi.fn())
    await start()
    expect(drafting.value).toBe(false)
    const [workspace, key] = open.mock.calls[0]
    expect(workspace).toBe('ws')
    expect(takeDraft(key)?.name).toBe('prices')
  })

  it('does nothing without a saved chat', async () => {
    const spy = vi.spyOn(AssistantService, 'draftAutomation')
    await useChatAutomation(ref('ws'), ref(null), vi.fn(), vi.fn()).start()
    expect(spy).not.toHaveBeenCalled()
  })

  it('reports the backend sentence on a failure and opens nothing', async () => {
    vi.spyOn(AssistantService, 'draftAutomation').mockRejectedValue(new Error('The model is busy right now.'))
    const open = vi.fn()
    const fail = vi.fn()
    await useChatAutomation(ref('ws'), ref('conv_1'), open, fail).start()
    expect(fail).toHaveBeenCalledWith('The model is busy right now.')
    expect(open).not.toHaveBeenCalled()
  })
})
