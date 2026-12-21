import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { AssistantService } from '../../../services/assistant/assistantService'

// What the service puts on the wire. Tests of the callers mock this service, so only this one sees the request body:
// "use_helpers" was once built by the caller and then dropped here, so the switch worked on the page and never reached
// the server.
describe('AssistantService.sendMessage', () => {
  const fetchMock = vi.fn()
  beforeEach(() => {
    fetchMock.mockReset()
    fetchMock.mockResolvedValue({ ok: true, json: async () => ({ status: 'running', conversation_id: 'c1' }) })
    vi.stubGlobal('fetch', fetchMock)
  })
  afterEach(() => vi.unstubAllGlobals())

  const bodyOf = (): Record<string, unknown> => JSON.parse(fetchMock.mock.lastCall![1].body as string)

  it('sends use_helpers when the message asked for helpers', async () => {
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'compare A and B', profile: 'research', use_helpers: true })
    expect(bodyOf()).toMatchObject({ workspace_id: 'ws', message: 'compare A and B', profile: 'research', use_helpers: true })
  })

  it('sends nothing about helpers when it did not ask', async () => {
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'hello' })
    expect(bodyOf()).not.toHaveProperty('use_helpers')
  })

  it('sends use_scene only when the 3D scene chip is on', async () => {
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'a house', use_scene: true })
    expect(bodyOf()).toMatchObject({ use_scene: true })
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'hello' })
    expect(bodyOf()).not.toHaveProperty('use_scene')
  })

  it('sends job only when a slash command put the chat in one', async () => {
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'sum it', job: 'script' })
    expect(bodyOf()).toMatchObject({ job: 'script' })
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'hello' })
    expect(bodyOf()).not.toHaveProperty('job')
  })

  it('sends tool_hint only when a menu line named a tool', async () => {
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'Build a script that', tool_hint: 'propose_script_source' })
    expect(bodyOf()).toMatchObject({ tool_hint: 'propose_script_source' })
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'hello' })
    expect(bodyOf()).not.toHaveProperty('tool_hint')
  })

  it('sends a one-message agent only when a turn command named one', async () => {
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'compare A and B', agent: 'research' })
    expect(bodyOf()).toMatchObject({ message: 'compare A and B', agent: 'research' })
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'hello' })
    expect(bodyOf()).not.toHaveProperty('agent')
  })

  it('keeps sending the model and the profile only when chosen', async () => {
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'hello', model: 'qwen', profile: 'builder' })
    expect(bodyOf()).toMatchObject({ model: 'qwen', profile: 'builder' })
    await AssistantService.sendMessage({ workspace_id: 'ws', message: 'hello' })
    expect(bodyOf()).not.toHaveProperty('model')
    expect(bodyOf()).not.toHaveProperty('profile')
  })
})
