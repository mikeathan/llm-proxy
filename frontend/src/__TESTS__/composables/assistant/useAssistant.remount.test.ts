import { describe, it, expect, vi, beforeEach } from 'vitest'
import { effectScope, nextTick, ref, watch } from 'vue'
import type { AgentEvent } from '../../../types'

// A fake of the live stream that behaves like the real one where it matters for
// this bug: every useSSEConnection() call is its own connection; connect() closes
// that connection's previous socket and opens a new one, which REPLAYS the run's
// recent events (session_started first) before delivering live events; a closed
// connection receives nothing. Everything between this edge and the UI is real.
interface FakeConnection {
  onMessage: (ev: AgentEvent) => void
  open: boolean
  connects?: number
  isConnected: ReturnType<typeof ref<boolean>>
}
const connections: FakeConnection[] = []
let recent: AgentEvent[] = []

vi.mock('../../../composables/network/useSSEConnection', () => ({
  useSSEConnection: (opts: { onMessage: (ev: AgentEvent) => void }) => {
    const conn: FakeConnection = { onMessage: opts.onMessage, open: false, isConnected: ref(false) }
    connections.push(conn)
    return {
      isConnected: conn.isConnected,
      connect: () => {
        conn.connects = (conn.connects ?? 0) + 1
        conn.open = true
        conn.isConnected.value = true
        // The server replays the run so far to a NEW subscriber, then streams live.
        for (const ev of recent) conn.onMessage(ev)
      },
      disconnect: () => {
        conn.open = false
        conn.isConnected.value = false
      },
    }
  },
}))

const service = {
  sendMessage: vi.fn(),
  listSessions: vi.fn(),
  getSession: vi.fn(),
  deleteSession: vi.fn(),
  cancelAgent: vi.fn(),
  submitGuardrailDecision: vi.fn(),
  getActiveRuns: vi.fn(),
}
vi.mock('../../../services/assistant/assistantService', () => ({ AssistantService: service }))
const banner = { show: vi.fn(), clear: vi.fn() }
vi.mock('../../../composables/ui/useAppBanner', () => ({ useAppBanner: () => banner }))

let nextId = 0
const ev = (type: string, payload: unknown, conversation_id = 'run-1'): AgentEvent =>
  ({ id: `e${++nextId}`, type, channel: 'assistant', conversation_id, payload }) as unknown as AgentEvent
const lifecycle = (phase: string, extra: Record<string, unknown> = {}): AgentEvent =>
  ev('lifecycle', { phase, conversation_id: 'run-1', workspace_id: 'ws', ...extra })

// What the server holds for a run in progress: session_started, then content.
const runSoFar = () => [
  lifecycle('session_started', { snippet: 'do the long task' }),
  ev('reasoning', 'planning the work'),
  ev('tool_call', { id: 'c1', type: 'function', function: { name: 'read_file', arguments: '{"path":"a.txt"}' } }),
  ev('tool_result', { id: 'c1', name: 'read_file', result: 'file a' }),
]

// A further step of the same run, arriving live after the replay.
const liveStep = (): AgentEvent[] => [
  ev('tool_call', { id: 'c2', type: 'function', function: { name: 'read_file', arguments: '{"path":"b.txt"}' } }),
  ev('tool_result', { id: 'c2', name: 'read_file', result: 'file b' }),
]

// A chat "page visit": a fresh effect scope standing in for the mounted
// AssistantChat component, so leaving the page can stop it like Vue does.
async function visit() {
  const { useAssistant } = await import('../../../composables/assistant/useAssistant')
  const scope = effectScope()
  const assistant = scope.run(() => useAssistant())!
  return { scope, assistant }
}

// What AssistantChat's onMounted does (initWorkspace), then the history click.
async function mountChat(assistant: Awaited<ReturnType<typeof visit>>['assistant']) {
  assistant.activeWorkspaceId.value = 'ws'
  assistant.newSession()
  await assistant.fetchSessions('ws')
  assistant.connectSSE()
}

const userAnchors = (a: Awaited<ReturnType<typeof visit>>['assistant']) =>
  a.messages.value.filter((m) => m.role === 'user' && m.content === 'do the long task').length

const toolCalls = (a: Awaited<ReturnType<typeof visit>>['assistant'], path: string) =>
  a.messages.value.flatMap((m) => m.segments ?? []).filter((seg) => seg.kind === 'tool_call' && String(seg.args).includes(path)).length

describe('returning to a chat whose run is still going', () => {
  beforeEach(async () => {
    vi.resetModules()
    vi.clearAllMocks()
    connections.length = 0
    nextId = 0
    recent = runSoFar()
    service.listSessions.mockResolvedValue([{ id: 'run-1', snippet: 'do the long task', updated_at: '2026-10-01T10:00:00Z' }])
    service.getSession.mockResolvedValue(null) // not on disk yet: a first turn that is still running
    service.getActiveRuns.mockResolvedValue({ assistant_running: true, automation_running: false, assistant_conversation_id: 'run-1' })
  })

  it('stops the first visit listening when the chat unmounts, so only one live connection remains', async () => {
    const first = await visit()
    await mountChat(first.assistant)
    first.assistant.reconcileRunningConversation('run-1')
    expect(connections.filter((c) => c.open)).toHaveLength(1)

    first.scope.stop() // the user moves to another page
    expect(connections.filter((c) => c.open), 'the unmounted chat must not keep a live connection').toHaveLength(0)

    const second = await visit()
    await mountChat(second.assistant)
    expect(connections.filter((c) => c.open)).toHaveLength(1)
  })

  it('shows each step of the running turn exactly once after leaving and opening it from the history list', async () => {
    const first = await visit()
    await mountChat(first.assistant)
    first.assistant.reconcileRunningConversation('run-1')
    first.scope.stop() // away on another page while the run goes on

    const second = await visit()
    await mountChat(second.assistant)
    second.assistant.reconcileRunningConversation('run-1')
    await second.assistant.loadSession('ws', 'run-1') // the click on the running conversation

    expect(second.assistant.messages.value.length, 'the running turn must appear').toBeGreaterThan(0)
    expect(userAnchors(second.assistant), 'the task appears once').toBe(1)
    expect(toolCalls(second.assistant, 'a.txt'), 'replayed step shown once').toBe(1)

    // The run keeps going: a live step must extend the turn once — not twice, not wiped.
    const live = liveStep()
    recent.push(...live)
    for (const e of live) for (const c of connections.filter((c) => c.open)) c.onMessage(e)
    await nextTick()
    expect(toolCalls(second.assistant, 'b.txt'), 'a live step must appear exactly once').toBe(1)
    expect(toolCalls(second.assistant, 'a.txt')).toBe(1)
    expect(userAnchors(second.assistant)).toBe(1)
  })

  it('looks the same as a chat that was never left', async () => {
    const control = await visit()
    await mountChat(control.assistant)
    control.assistant.reconcileRunningConversation('run-1')
    for (const e of liveStep()) for (const c of connections.filter((c) => c.open)) c.onMessage(e)
    const expected = JSON.stringify(control.assistant.messages.value)

    vi.resetModules()
    connections.length = 0
    nextId = 0
    recent = runSoFar()
    const first = await visit()
    await mountChat(first.assistant)
    first.assistant.reconcileRunningConversation('run-1')
    first.scope.stop()
    const second = await visit()
    await mountChat(second.assistant)
    second.assistant.reconcileRunningConversation('run-1')
    await second.assistant.loadSession('ws', 'run-1')
    const live = liveStep()
    for (const e of live) for (const c of connections.filter((c) => c.open)) c.onMessage(e)
    await nextTick()
    expect(JSON.stringify(second.assistant.messages.value)).toBe(expected)
  })
})

// Opening the chat while a run is going: the chat must connect to the live
// stream once. Connecting, then clearing the turn and connecting again to load
// the same run, replays it twice and blanks the screen in between.
describe('opening the chat panel while a run is going', () => {
  beforeEach(async () => {
    vi.resetModules()
    vi.clearAllMocks()
    connections.length = 0
    nextId = 0
    recent = runSoFar()
    service.listSessions.mockResolvedValue([{ id: 'run-1', snippet: 'do the long task', updated_at: '2026-10-01T10:00:00Z' }])
    service.getSession.mockResolvedValue(null)
  })

  const replays = () => connections.reduce((n, c) => n + (c.connects ?? 0), 0)

  it('with no conversation selected, adopts the running run from one replay', async () => {
    const { assistant } = await visit()
    assistant.reconcileRunningConversation('run-1')
    await assistant.openWorkspace('ws', null)

    expect(replays()).toBe(1)
    expect(assistant.currentSessionId.value).toBe('run-1')
    expect(userAnchors(assistant)).toBe(1)
  })

  it('with the running conversation in the URL, loads it from one replay', async () => {
    const { assistant } = await visit()
    assistant.reconcileRunningConversation('run-1')
    const snapshots: number[] = []
    const stop = watch(assistant.messages, (m) => snapshots.push(m.length), { deep: true, flush: 'sync' })
    await assistant.openWorkspace('ws', 'run-1')
    stop()

    expect(replays()).toBe(1)
    expect(userAnchors(assistant)).toBe(1)
    // The screen is cleared once when the chat opens and never again afterwards.
    const wiped = snapshots.slice(snapshots.findIndex((n) => n > 0)).filter((n) => n === 0)
    expect(wiped, 'the running turn must not be wiped after it appeared').toHaveLength(0)
  })

  it('with a finished conversation in the URL, loads it from disk', async () => {
    service.getSession.mockResolvedValue({ id: 'done-1', history: [{ role: 'user', content: 'earlier question' }, { role: 'assistant', content: 'earlier answer' }] })
    const { assistant } = await visit()
    await assistant.openWorkspace('ws', 'done-1')

    expect(service.getSession).toHaveBeenCalledWith('ws', 'done-1')
    expect(assistant.messages.value.length).toBeGreaterThan(0)
    expect(replays()).toBe(0)
  })
})

// The app learns which conversation is running from the 10 s /active-runs poll. Anything that happens before the first
// answer must not decide "not running": that opened the live run from disk (phase done, nothing streaming) and let a
// session-list refresh clear the flag session_started had just set.
describe('a run the app has not been told about yet', () => {
  const running = { assistant_running: true, automation_running: false, assistant_conversation_id: 'run-1' }
  const onDisk = { id: 'run-1', history: [{ role: 'user', content: 'do the long task' }] }
  beforeEach(() => {
    vi.resetModules()
    vi.clearAllMocks()
    connections.length = 0
    nextId = 0
    recent = runSoFar()
    service.listSessions.mockResolvedValue([{ id: 'run-1', snippet: 'do the long task', updated_at: '2026-10-01T10:00:00Z' }])
    service.getSession.mockResolvedValue(onDisk)
    service.getActiveRuns.mockResolvedValue(running)
  })

  it('a deep link to it streams the run, not the disk snapshot, before the poll has answered', async () => {
    const { assistant } = await visit()
    await assistant.openWorkspace('ws', 'run-1') // no reconcileRunningConversation: the poll has not answered

    expect(connections.filter((c) => c.open), 'the live stream must be connected').toHaveLength(1)
    expect(toolCalls(assistant, 'a.txt'), 'the replayed step is shown once').toBe(1)
    expect(assistant.phase.value).not.toBe('done')
  })

  it('clicking it in the history list streams it even when the list does not flag it running', async () => {
    const { assistant } = await visit()
    await mountChat(assistant)
    await assistant.loadSession('ws', 'run-1')

    expect(connections.filter((c) => c.open)).toHaveLength(1)
    expect(toolCalls(assistant, 'a.txt')).toBe(1)
    expect(assistant.sessions.value.find((s) => s.id === 'run-1')?.running).toBe(true)
  })

  it('a conversation that is not running still opens from disk and asks once', async () => {
    service.getActiveRuns.mockResolvedValue({ assistant_running: false, automation_running: false, assistant_conversation_id: '' })
    const { assistant } = await visit()
    await assistant.openWorkspace('ws', 'run-1')

    expect(service.getSession).toHaveBeenCalledWith('ws', 'run-1')
    expect(connections.reduce((n, c) => n + (c.connects ?? 0), 0)).toBe(0)
    expect(assistant.phase.value).toBe('done')
  })

  it('an unreachable /active-runs falls back to the disk snapshot instead of failing the open', async () => {
    service.getActiveRuns.mockRejectedValue(new Error('offline'))
    const { assistant } = await visit()
    await assistant.openWorkspace('ws', 'run-1')

    expect(service.getSession).toHaveBeenCalledWith('ws', 'run-1')
    expect(assistant.messages.value.length).toBeGreaterThan(0)
  })

  it('a session-list refresh in the first seconds keeps the running flag session_started set', async () => {
    const { assistant } = await visit()
    await mountChat(assistant) // connects: the replay's session_started flags run-1 running
    expect(assistant.sessions.value.find((s) => s.id === 'run-1')?.running).toBe(true)

    await assistant.fetchSessions('ws') // before any /active-runs answer
    expect(assistant.sessions.value.find((s) => s.id === 'run-1')?.running, 'the flag must survive the refresh').toBe(true)
  })
})

// Switching away to a finished conversation and back to the running one, inside one mounted chat.
describe('switching to another conversation and back to the running one', () => {
  beforeEach(() => {
    vi.resetModules()
    vi.clearAllMocks()
    connections.length = 0
    nextId = 0
    recent = runSoFar()
    service.listSessions.mockResolvedValue([
      { id: 'run-1', snippet: 'do the long task', updated_at: '2026-10-01T10:00:00Z' },
      { id: 'old-1', snippet: 'an old chat', updated_at: '2026-10-01T09:00:00Z' },
    ])
    service.getSession.mockImplementation(async (_ws: string, id: string) =>
      id === 'old-1' ? { id: 'old-1', history: [{ role: 'user', content: 'hi' }, { role: 'assistant', content: 'hello' }] } : null)
    service.getActiveRuns.mockResolvedValue({ assistant_running: true, automation_running: false, assistant_conversation_id: 'run-1' })
  })

  it('shows the running turn again, once', async () => {
    const { assistant } = await visit()
    await mountChat(assistant)
    assistant.reconcileRunningConversation('run-1')
    await assistant.loadSession('ws', 'run-1')
    expect(userAnchors(assistant)).toBe(1)

    await assistant.loadSession('ws', 'old-1')
    expect(assistant.currentSessionId.value).toBe('old-1')
    // the run keeps streaming while another conversation is on screen
    const live = liveStep()
    recent.push(...live)
    for (const e of live) for (const c of connections.filter((c) => c.open)) c.onMessage(e)

    await assistant.loadSession('ws', 'run-1')
    expect(assistant.messages.value.length, 'the running turn must appear').toBeGreaterThan(0)
    expect(userAnchors(assistant)).toBe(1)
    expect(toolCalls(assistant, 'a.txt')).toBe(1)
    expect(toolCalls(assistant, 'b.txt')).toBe(1)
  })
})

// The list can still say "running" for a turn the server has finished (the completed event was missed, or the turn answered and only next steps were
// left): the server clears its replay when the turn ends, so waiting on the stream shows a blank page for ever. The server's answer decides.
describe('opening a conversation the list still flags running after the server finished it', () => {
  it('opens it from disk and clears the stale flag', async () => {
    vi.resetModules()
    vi.clearAllMocks()
    connections.length = 0
    recent = [] // the server cleared its replay when the turn ended
    service.listSessions.mockResolvedValue([{ id: 'run-1', snippet: 'do the long task', updated_at: '2026-10-01T10:00:00Z', running: true }])
    service.getSession.mockResolvedValue({ id: 'run-1', history: [{ role: 'user', content: 'do the long task' }, { role: 'assistant', content: 'done' }] })
    service.getActiveRuns.mockResolvedValue({ assistant_running: false, automation_running: false, assistant_conversation_id: '' })
    const { assistant } = await visit()
    assistant.activeWorkspaceId.value = 'ws'
    await assistant.fetchSessions('ws')
    await assistant.loadSession('ws', 'run-1')
    expect(userAnchors(assistant), 'the saved conversation is shown').toBe(1)
    expect(assistant.sessions.value.find((s) => s.id === 'run-1')?.running).toBe(false)
  })
})
