import { describe, it, expect, vi, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ChatBubble from '../../../../components/AgentIde/assistant/ChatBubble.vue'
import type { Turn } from '../../../../types/message'

const MarkdownViewerStub = {
  props: ['content', 'variant'],
  template: '<div class="md-stub" :data-variant="variant">{{ content }}</div>',
}

const stubs = {
  MarkdownViewer: MarkdownViewerStub,
  Icon: true,
  ToolCallSegment: true,
}

function turn(overrides: Partial<Turn> = {}): Turn {
  return {
    userMessage: 'list files',
    finalAnswer: '',
    segments: [],
    messages: [],
    ...overrides,
  }
}

function mountBubble(props: Partial<Record<string, unknown>> = {}) {
  return mount(ChatBubble, {
    props: {
      turn: turn(),
      idx: 0,
      loading: true,
      thinking: true,
      liveReasoning: '',
      paused: false,
      isLastTurn: true,
      phase: 'thinking',
      isInsetCollapsed: false,
      isSegExpanded: () => false,
      ...props,
    },
    global: { stubs },
  })
}

describe('ChatBubble live reasoning gating', () => {
  it('renders live reasoning (via MarkdownViewer) in the last (live) turn while streaming', async () => {
    const wrapper = mountBubble({ liveReasoning: 'new run thinking…', isLastTurn: true, phase: 'thinking' })
    expect(wrapper.find('.inset-reasoning--live').exists()).toBe(true)
    // Live reasoning renders with full markdown again (GPU audit confirmed
    // markdown is not a GPU driver; the plain-text experiment was reverted).
    expect(wrapper.find('.inset-reasoning--live').text()).toContain('new run thinking…')
  })

  it('does NOT render live reasoning text in a historical (non-last) turn, even while a new run streams', async () => {
    // Regression: after retry, the new run's shared liveReasoning ref used to
    // bleed into the previous (errored/cancelled) turn's expanded inset.
    const wrapper = mountBubble({
      liveReasoning: 'new run thinking…',
      isLastTurn: false,
      idx: 0,
      phase: 'thinking',
    })
    // A turn with no steps has no timeline at all (no empty wrapper to add a gap
    // above its answer); the new run's thinking must not appear in it either way.
    expect(wrapper.find('.bubble-inset-wrap').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('new run thinking…')
  })

  it('keeps a historical turn that has steps mounted but hides the live block, so collapse stays flicker-free', async () => {
    const wrapper = mountBubble({
      turn: turn({ segments: [{ kind: 'reasoning', text: 'earlier thought' }] }),
      liveReasoning: 'new run thinking…',
      isLastTurn: false,
      idx: 0,
      phase: 'thinking',
    })
    const live = wrapper.find('.inset-reasoning--live')
    expect(live.exists()).toBe(true)
    expect(live.attributes('style')).toContain('display: none')
  })

  it('shows a failed historical turn as a sentence with its fix, the raw error behind Details', async () => {
    const wrapper = mountBubble({
      turn: turn({ segments: [{ kind: 'error', message: 'The model server rejected the request (HTTP 400): Request is missing x-opencode-session' }] }),
      liveReasoning: 'new run thinking…',
      isLastTurn: false,
      idx: 0,
      phase: 'thinking',
    })
    // The error is not folded into the steps: the turn says it failed and what to do (audit 2026-11-26, U2).
    const failure = wrapper.get('[data-test="run-failure"]')
    expect(failure.text()).toContain("The model's provider turned the request down.")
    expect(wrapper.get('.activity-line').text()).toBe('Failed')
    expect(wrapper.find('[data-test="run-failure-details"]').exists()).toBe(false)
    await failure.get('.turn-failure-details').trigger('click')
    expect(wrapper.get('[data-test="run-failure-details"]').text()).toContain('x-opencode-session')
    await failure.findAllComponents({ name: 'BaseButton' }).find((b: { text: () => string }) => b.text().includes('Try again'))!.trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
    // The live-reasoning block is v-show'd (kept in the DOM to avoid
    // expand/collapse flicker) — it must be hidden via display:none, not shown.
    const live = wrapper.find('.inset-reasoning--live')
    expect(live.exists()).toBe(true)
    expect(live.attributes('style')).toContain('display: none')
    // ...and the new run's live text must not be visible in it.
    expect(wrapper.find('.inset-reasoning--live').text()).toContain('new run thinking…')
  })
})

describe('ChatBubble copy', () => {
  it('offers copying a finished answer as its markdown', () => {
    const wrapper = mountBubble({ turn: turn({ finalAnswer: '## Done\n- a' }), loading: false, thinking: false, phase: 'done' })
    const copy = wrapper.findComponent({ name: 'CopyButton' })
    expect(copy.exists()).toBe(true)
    expect(copy.props('text')).toBe('## Done\n- a')
    expect(copy.props('title')).toBe('Copy answer')
  })

  it('offers nothing to copy while the answer is still streaming', () => {
    const wrapper = mountBubble({ turn: turn({ finalAnswer: 'partial' }), loading: true, isLastTurn: true, phase: 'generating' })
    expect(wrapper.findComponent({ name: 'CopyButton' }).exists()).toBe(false)
  })
})

const tool = (name: string) => ({ kind: 'tool_call' as const, name, args: '{}', status: 'success' as const })

describe('ChatBubble layout', () => {
  afterEach(() => vi.useRealTimers())

  const finished = (over: Partial<Record<string, unknown>> = {}) =>
    mountBubble({ loading: false, thinking: false, isLastTurn: false, phase: 'done', isInsetCollapsed: true, ...over })

  it('sums a finished turn up in one line that opens its steps', () => {
    const w = finished({
      turn: turn({ finalAnswer: 'Answer', segments: [{ kind: 'reasoning', text: 'plan' }, tool('read_file'), tool('internet_search')] }),
    })
    // It names what was done, not how many steps there were.
    const line = w.get('button.activity-line')
    expect(line.text()).toContain('Read a file, searched the web')
    expect(line.attributes('aria-expanded')).toBe('false')
    expect(w.findAll('ol.timeline > :not(.inset-reasoning--live)')).toHaveLength(3)
    expect(w.get('ol.timeline').element.closest('.bubble-inset-wrap')?.classList.contains('collapsed')).toBe(true)
  })

  it('has no activity line when a turn answered without any work', () => {
    expect(finished({ turn: turn({ finalAnswer: 'Hi there' }) }).find('button.activity-line').exists()).toBe(false)
  })

  it('renders the answer as a document and reasoning compact', () => {
    const w = finished({ isInsetCollapsed: false, turn: turn({ finalAnswer: 'Answer', segments: [{ kind: 'reasoning', text: 'plan' }] }) })
    expect(w.get('.turn-answer .md-stub').attributes('data-variant')).toBe('document')
    expect(w.get('.inset-reasoning .md-stub').attributes('data-variant')).toBe('compact')
  })

  it('leaves no empty thinking row under a finished turn', () => {
    expect(finished({ turn: turn({ finalAnswer: 'Answer' }) }).find('.bubble-paused').exists()).toBe(false)
  })

  it('keeps the thinking row reserved while the live turn runs', () => {
    const w = mountBubble({ turn: turn({ segments: [tool('read_file')] }), loading: true, isLastTurn: true, phase: 'working', paused: false })
    expect(w.find('.bubble-paused').classes()).toContain('bubble-paused--hidden')
  })

  it('says how long a turn watched live worked, once it finishes', async () => {
    vi.useFakeTimers()
    const w = mountBubble({ turn: turn({ segments: [tool('read_file')] }), loading: true, isLastTurn: true, phase: 'working' })
    expect(w.get('button.activity-line').text()).toContain('Working · 1 step')
    await vi.advanceTimersByTimeAsync(75_000)
    expect(w.get('.activity-time').text()).toBe('1m 15s')
    await w.setProps({ loading: false, phase: 'done', turn: turn({ finalAnswer: 'Done', segments: [tool('read_file')] }) })
    expect(w.get('button.activity-line').text()).toContain('Read a file · 1m 15s')
  })

  it('shows an older turn as finished while a new run is live', () => {
    const w = mountBubble({ turn: turn({ finalAnswer: 'Earlier answer' }), loading: true, isLastTurn: false, phase: 'thinking' })
    expect(w.get('.turn-answer').text()).toContain('Earlier answer')
  })

  it('folds a thought to one line until it is opened, without doubling its own "Thought:" prefix', async () => {
    const w = finished({ isInsetCollapsed: false, turn: turn({ finalAnswer: 'A', segments: [{ kind: 'reasoning', text: 'Thought: check node first' }] }) })
    const toggle = w.get('[data-test="thought-toggle"]')
    expect(toggle.text()).toBe('Thought: check node first')
    const committed = '.inset-reasoning:not(.inset-reasoning--live) .md-stub'
    expect(w.find(committed).exists()).toBe(false)
    await toggle.trigger('click')
    expect(w.get(committed).text()).toBe('check node first')
  })
})

describe('ChatBubble run record', () => {
  const run = { model: 'qwen3.6-35b', started_at: '2026-10-01T10:00:00Z', duration_ms: 42_400, prompt_tokens: 1200, completion_tokens: 85 }
  const reloaded = (over: Partial<Record<string, unknown>> = {}) =>
    mountBubble({ loading: false, thinking: false, isLastTurn: true, phase: 'done', isInsetCollapsed: true, ...over })

  it('says how long a reloaded turn worked, from its stored record', () => {
    const w = reloaded({ turn: turn({ finalAnswer: 'A', segments: [tool('read_file'), tool('internet_search')], run }) })
    expect(w.get('button.activity-line').text()).toContain('Read a file, searched the web · 42s')
  })

  it('names the model and the tokens it generated under the answer', () => {
    const meta = reloaded({ turn: turn({ finalAnswer: 'A', run }) }).get('.turn-meta')
    expect(meta.text()).toContain('qwen3.6-35b')
    expect(meta.text()).toContain('85 tokens')
    expect(meta.get('[title]').attributes('title')).toBe('85 tokens generated · 1.2K prompt tokens processed')
  })

  it('shows only what was recorded', () => {
    expect(reloaded({ turn: turn({ finalAnswer: 'A' }) }).find('.turn-meta').exists()).toBe(false)
    const noTokens = reloaded({ turn: turn({ finalAnswer: 'A', run: { model: 'gpt-x', duration_ms: 1000 } }) }).get('.turn-meta')
    expect(noTokens.text()).toBe('gpt-x')
  })

  // An explicit "remember …" is saved by the backend before the run starts; the turn says so, and it survives a reload.
  it('says what was saved to memory from the message, and nothing when nothing was', () => {
    const saved = reloaded({ turn: turn({ finalAnswer: 'A', run: { memory_saved: ['the staging DB runs on port 5433', 'answer briefly'] } }) }).get('[data-test="memory-saved"]')
    expect(saved.text()).toContain('Remembered: the staging DB runs on port 5433; answer briefly')
    expect(reloaded({ turn: turn({ finalAnswer: 'A', run: { model: 'gpt-x' } }) }).find('[data-test="memory-saved"]').exists()).toBe(false)
    expect(reloaded({ turn: turn({ finalAnswer: 'A' }) }).find('[data-test="memory-saved"]').exists()).toBe(false)
  })

  describe('Undo on a memory save', () => {
    const created = [{ workspace: 'ws', id: 7, text: 'the port is 5433' }]
    const run = { memory_saved: ['the port is 5433', 'answer briefly'], memory_created: created }

    it('offers Undo only for the entries the turn created, and reports it removed', async () => {
      const undoMemory = vi.fn().mockResolvedValue(undefined)
      const w = reloaded({ turn: turn({ finalAnswer: 'A', run }), undoMemory })
      await w.get('[data-test="memory-undo"]').trigger('click')
      expect(undoMemory).toHaveBeenCalledWith(created)
      await flushPromises()
      expect(w.find('[data-test="memory-undo"]').exists()).toBe(false)
      expect(w.get('[data-test="memory-undone"]').text()).toContain('removed')
    })

    it('keeps the Memory panel hint for a turn that merged a fact into an older one', () => {
      const w = reloaded({ turn: turn({ finalAnswer: 'A', run: { memory_saved: ['answer briefly'] } }), undoMemory: vi.fn() })
      expect(w.find('[data-test="memory-undo"]').exists()).toBe(false)
      expect(w.text()).toContain('remove it in the Memory panel')
    })

    it('says so when it could not remove the entry, and allows another try', async () => {
      const w = reloaded({ turn: turn({ finalAnswer: 'A', run }), undoMemory: vi.fn().mockRejectedValue(new Error('x')) })
      await w.get('[data-test="memory-undo"]').trigger('click')
      await flushPromises()
      expect(w.get('[role="alert"]').text()).toContain('could not remove it')
      expect(w.find('[data-test="memory-undo"]').exists()).toBe(true)
    })

    it('is not offered on an automation run, which has no one to undo for', () => {
      const w = reloaded({ turn: turn({ finalAnswer: 'A', run }), undoMemory: vi.fn(), readOnly: true })
      expect(w.find('[data-test="memory-undo"]').exists()).toBe(false)
    })
  })

  describe('Try with another model', () => {
    const failed = turn({ segments: [{ kind: 'error', message: 'HTTP 429 rate limit' }], run: { model: 'glm-a' } })
    const retryModels = [{ value: 'glm-a', label: 'glm-a' }, { value: 'qwen', label: 'Qwen', group: 'vertex' }]
    const mountFailed = (extra: Record<string, unknown> = {}) => mountBubble({ turn: failed, loading: false, thinking: false, isLastTurn: true, phase: 'done', retryModels, ...extra })

    it('lists the other models, not the one the turn ran on, and retries with the one chosen', async () => {
      const w = mountFailed()
      const options = w.get('[data-test="retry-model"]').findAll('option').map((o) => o.text())
      expect(options).toEqual(['Try another model…', 'Qwen on vertex'])
      await w.get('[data-test="retry-model"]').setValue('qwen')
      expect(w.emitted('retry')).toEqual([['qwen']])
    })

    it('offers neither retry on an automation run', () => {
      const w = mountFailed({ readOnly: true })
      expect(w.find('[data-test="retry-model"]').exists()).toBe(false)
      expect(w.text()).not.toContain('Try again')
      expect(w.find('[data-test="run-failure"]').exists()).toBe(true)
    })
  })

  // A tool that became unavailable during the turn (e.g. a rejected search key) is shown under the answer whatever
  // the model wrote, and survives a reload.
  it("shows the turn's tool warnings, and nothing when there were none", () => {
    const warning = 'internet_search unavailable: brave API error (status 422) — check its configuration in Settings'
    const shown = reloaded({ turn: turn({ finalAnswer: 'A', run: { warnings: [warning] } }) }).get('[data-test="run-warnings"]')
    expect(shown.text()).toContain(warning)
    expect(reloaded({ turn: turn({ finalAnswer: 'A', run: { model: 'gpt-x' } }) }).find('[data-test="run-warnings"]').exists()).toBe(false)
  })
})

describe('ChatBubble question from the assistant', () => {
  const ended = turn({
    finalAnswer: 'Which <b>sensor</b>?\n\n- Garden\n- Greenhouse',
    segments: [{ kind: 'tool_call', name: 'ask_owner', args: '{}', status: 'success' }],
  })
  const mountAsked = (props: Record<string, unknown> = {}) => mountBubble({ turn: ended, loading: false, thinking: false, phase: 'done', ...props })

  it('draws the question with a button per choice in place of the answer, as text', async () => {
    const wrapper = mountAsked()
    expect(wrapper.find('.turn-answer').exists()).toBe(false)
    expect(wrapper.get('[data-test="owner-question"] p').text()).toBe('Which <b>sensor</b>?')
    const choices = wrapper.findAll('[data-test="owner-choice"]')
    expect(choices.map((c) => c.text())).toEqual(['Garden', 'Greenhouse'])
    await choices[1]!.trigger('click')
    expect(wrapper.emitted('choose')).toEqual([['Greenhouse']])
  })

  it.each([
    ['the conversation moved on', { isLastTurn: false }],
    ['another run is going', { isLastTurn: false, loading: true }],
    ['nobody can answer here', { readOnly: true }],
  ])('keeps only the question when %s', (_name, props) => {
    const wrapper = mountAsked(props)
    expect(wrapper.get('[data-test="owner-question"]').text()).toBe('Which <b>sensor</b>?')
    expect(wrapper.find('[data-test="owner-choice"]').exists()).toBe(false)
  })
})
