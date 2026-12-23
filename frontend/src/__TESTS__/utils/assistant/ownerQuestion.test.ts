import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { ownerQuestionOf } from '../../../utils/assistant/ownerQuestion'
import { useMessageBuilder } from '../../../utils/message/messageBuilder'
import { buildSegmentsFromHistory, groupTurns } from '../../../utils/message/turnGrouper'
import type { AssistantMessage, Segment } from '../../../types/assistant'
import type { AgentEvent } from '../../../types/dispatcher'

const asked = (status: 'success' | 'error' = 'success'): Segment[] => [{ kind: 'tool_call', name: 'ask_owner', args: '{}', status }]

describe('ownerQuestionOf', () => {
  it('reads the question and its choices from the turn it ended', () => {
    expect(ownerQuestionOf({ segments: asked(), finalAnswer: 'Which sensor?\n\n- Garden\n- a - b\n- /srv/data' }))
      .toEqual({ question: 'Which sensor?', choices: ['Garden', 'a - b', '/srv/data'] })
  })

  it('is null for anything else', () => {
    const list = 'Two sensors:\n\n- Garden\n- Greenhouse'
    expect(ownerQuestionOf({ segments: [], finalAnswer: list })).toBeNull()
    expect(ownerQuestionOf({ segments: asked('error'), finalAnswer: list })).toBeNull()
    expect(ownerQuestionOf({ segments: asked(), finalAnswer: 'Stopped.' })).toBeNull()
    expect(ownerQuestionOf({ segments: asked(), finalAnswer: `${list}\n\nWhich one?` })).toBeNull()
    expect(ownerQuestionOf({ segments: asked(), finalAnswer: '' })).toBeNull()
  })

  // The events and messages of one real turn, in the order endWithQuestion (backend/internal/core/assistant/owner_question.go) sends and keeps them.
  const text = 'Which sensor?\n\n- Garden\n- Greenhouse'
  const call = { id: 'c1', type: 'function', function: { name: 'ask_owner', arguments: '{"question":"Which sensor?","choices":["Garden","Greenhouse"]}' } }
  const user: AssistantMessage = { role: 'user', content: 'show the sensor' }

  it('is read from a live run and, the same, from the saved conversation', () => {
    const messages = ref<AssistantMessage[]>([user])
    const builder = useMessageBuilder(messages, { finalizeOn: 'lifecycle' })
    const events = [
      { type: 'tool_call', payload: call },
      { type: 'tool_result', payload: { id: 'c1', name: 'ask_owner', result: 'Asked.' } },
      { type: 'message', payload: { role: 'assistant', content: '', tool_calls: [call] } },
      { type: 'message', payload: { role: 'assistant', content: text } },
      { type: 'lifecycle', payload: { phase: 'completed', content: text } },
    ]
    for (const ev of events) builder.handleEvent(ev as unknown as AgentEvent)
    const want = { question: 'Which sensor?', choices: ['Garden', 'Greenhouse'] }
    const live = groupTurns(messages.value)
    expect(live).toHaveLength(1)
    expect(ownerQuestionOf(live[0]!)).toEqual(want)

    const saved = [user, { role: 'assistant', content: '', tool_calls: [call] }, { role: 'tool', content: '"Asked."', tool_call_id: 'c1' }, { role: 'assistant', content: text }]
    expect(ownerQuestionOf(groupTurns(buildSegmentsFromHistory(saved as AssistantMessage[]))[0]!)).toEqual(want)
  })
})
