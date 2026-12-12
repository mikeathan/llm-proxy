import { describe, expect, it } from 'vitest'
import { chatDraftToPayload, DAILY_MORNING_CRON } from '../../utils/assistant/chatDraft'
import type { AutomationDraftResponse } from '../../types/setup'

const draft = (over: Partial<AutomationDraftResponse> = {}): AutomationDraftResponse => ({
  name: 'prices', task_file_path: 'prices.md', task_content: 'Goal', allowed_tools: ['fetch_url'], network_grant: '', suggested_trigger: 'manual', warnings: [], ...over,
})

describe('chatDraftToPayload', () => {
  it('maps a daily suggestion to the 07:00 cron and keeps the tool limit', () => {
    const p = chatDraftToPayload(draft({ suggested_trigger: 'daily' }), 'ws')
    expect(p.trigger).toEqual({ type: 'cron', value: DAILY_MORNING_CRON })
    expect(p.tools).toEqual(['fetch_url'])
    expect(p.workspace_id).toBe('ws')
  })
  it('is manual otherwise and carries warnings as notes', () => {
    const p = chatDraftToPayload(draft({ warnings: ['fetch_url failed once'] }), 'ws')
    expect(p.trigger.type).toBe('manual')
    expect(p.notes).toEqual(['fetch_url failed once'])
  })
  it('leaves notes off when there are no warnings', () => {
    expect(chatDraftToPayload(draft(), 'ws')).not.toHaveProperty('notes')
  })
})
