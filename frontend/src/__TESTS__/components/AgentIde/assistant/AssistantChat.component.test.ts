import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { ref, shallowRef } from 'vue'
import { memoryStorage } from '../../../helpers/memoryStorage'
import type { RunEnd, SessionBrief } from '../../../../types/assistant'
import { AssistantService } from '../../../../services/assistant/assistantService'
import { stageDraft } from '../../../../composables/assistant/useComposerDraft'

const a = {
  loading: ref(false),
  runToken: ref(0),
  runEnd: shallowRef<RunEnd | null>(null),
  messages: ref([]),
  sessions: ref<SessionBrief[]>([{ id: 's1', snippet: 'Plan the move', updated_at: new Date().toISOString() }]),
  currentSessionId: ref<string | null>(null),
  conversationProfile: ref(''),
  helpersOn: ref(false),
  sceneOn: ref(false),
  pendingDecision: ref<unknown>(null),
  submitDecision: vi.fn(),
  setupCards: ref<unknown[]>([]),
  dismissSetup: vi.fn(),
  draftCards: ref<unknown[]>([]),
  dismissDraft: vi.fn(),
  markDraftSaved: vi.fn(),
  panelDraftCards: ref<unknown[]>([]),
  dismissPanelDraft: vi.fn(),
  markPanelDraftAdded: vi.fn(),
  watchDraftCards: ref<unknown[]>([]),
  dismissWatchDraft: vi.fn(),
  markWatchDraftStarted: vi.fn(),
  boardDraftCards: ref<unknown[]>([]),
  dismissBoardDraft: vi.fn(),
  markBoardDraftAdded: vi.fn(),
  scriptDraftCards: ref<unknown[]>([]),
  dismissScriptDraft: vi.fn(),
  markScriptDraftAdded: vi.fn(),
  markScriptDraftPlaced: vi.fn(),
  markScriptDraftReplaced: vi.fn(),
  sourceDraftCards: ref<unknown[]>([]),
  placesMapCards: ref<unknown[]>([]),
  dismissPlacesMap: vi.fn(),
  dismissSourceDraft: vi.fn(),
  thinking: ref(false),
  liveReasoning: ref(''),
  paused: ref(false),
  phase: ref('idle'),
  modelBusy: ref<string | null>(null),
  dismissModelBusy: vi.fn(),
  sseConnected: ref(true),
  fetchSessions: vi.fn(),
  refreshSessions: vi.fn(),
  loadSession: vi.fn(),
  newSession: vi.fn(),
  openWorkspace: vi.fn(),
  sendMessage: vi.fn(),
  deleteSession: vi.fn(),
  deleteSessionsByIds: vi.fn(),
  deleteAllSessions: vi.fn(),
  cancelSession: vi.fn(),
  cancel: vi.fn(),
  liveEvents: ref([]),
  nextSteps: ref<unknown[]>([]),
  nextStepsWaiting: ref(false),
}
vi.mock('../../../../composables/assistant/useAssistant', () => ({ useAssistant: () => a }))
const review = {
  open: ref(false), loading: ref(false), saving: ref(false), error: ref(''), items: ref([]), selectedCount: ref(0),
  start: vi.fn(), toggle: vi.fn(), save: vi.fn().mockResolvedValue(0), close: vi.fn(),
}
vi.mock('../../../../composables/memory/useMemoryReview', () => ({ useMemoryReview: () => review }))
// The picker (empty = the primary) and what the server says the live run is on.
const picker = { model: ref(''), options: ref([]), primary: ref('Qwen3.6 35B A3B') }
vi.mock('../../../../composables/assistant/useAssistantModel', () => ({ useAssistantModel: () => picker }))
const active = { assistantModel: ref(''), assistantConversationId: ref(''), polledWorkspaceId: ref<string | null>(null) }
vi.mock('../../../../composables/assistant/useRunningActivity', () => ({ runningActivitySnapshot: () => active }))
const confirm = vi.fn()
vi.mock('../../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))

const catalog = [
  { id: 'builder', name: 'Builder', summary: 'Builds.', source: 'builtin', answer_first: false, may_ask: true, memory_save: 'model', reminders: false, default_for: [] },
  { id: 'general', name: 'General', summary: 'Everyday assistant.', source: 'builtin', answer_first: true, may_ask: true, memory_save: 'model', reminders: true, default_for: ['assistant'] },
  { id: 'research', name: 'Research', summary: 'Finds and cites.', source: 'builtin', answer_first: true, may_ask: true, memory_save: 'model', reminders: false, delegates: ['web-researcher'], default_for: [] },
]
const profileService = vi.hoisted(() => ({ list: vi.fn() }))
vi.mock('../../../../services/profile/profileService', () => ({ ProfileService: profileService }))
const helpersService = vi.hoisted(() => ({ status: vi.fn() }))
vi.mock('../../../../services/helpers/helpersService', () => ({ HelpersService: helpersService }))
const dispatcher = vi.hoisted(() => ({ getWorkspaceConfig: vi.fn() }))
vi.mock('../../../../services/automation/dispatcherService', () => ({ DispatcherService: dispatcher }))

const netaudit = vi.hoisted(() => ({ previewScope: vi.fn(), scope: vi.fn(), updateScope: vi.fn() }))
vi.mock('../../../../services/netaudit/netauditService', () => ({ NetauditService: netaudit }))
const service_preview_default = () => netaudit.previewScope.mockResolvedValue({ ranges: [], added: [{ cidr: '10.0.0.0/24', hosts: 254 }], widens: true })

const commandService = vi.hoisted(() => ({ list: vi.fn(), run: vi.fn(), preview: vi.fn() }))
vi.mock('../../../../services/commands/commandService', () => ({ CommandService: commandService }))

import AssistantChat from '../../../../components/AgentIde/assistant/AssistantChat.vue'
import { useSidebarChats } from '../../../../composables/ui/useSidebarChats'
import { markBuilding } from '../../../../utils/assistant/buildingSessions'
import ChatMessages from '../../../../components/AgentIde/assistant/ChatMessages.vue'

// Every chat mounted by a test, so it can be taken down: the queued message is shared by the whole app, and a chat left
// mounted would go on handling the next test's run endings.
const mounted: Array<Pick<VueWrapper, 'find' | 'unmount'>> = []
function track<W extends Pick<VueWrapper, 'find' | 'unmount'>>(wrapper: W): W {
  mounted.push(wrapper)
  return wrapper
}

function mountChat() {
  const w = track(mount(AssistantChat, { props: { workspaceId: 'ws' }, global: { stubs: { Icon: true, teleport: true, ChatMessages: { template: '<div />', methods: { scrollToBottom() {} } }, GuardrailBanner: true, RouterLink: { template: '<a><slot /></a>' } } } }))
  const button = (name: RegExp) => w.findAll('button').find((b) => name.test(b.attributes('aria-label') ?? '') || name.test(b.text()))
  const status = () => w.get('[data-test="chat-status"]').text()
  return { w, button, status }
}

describe('AssistantChat', () => {
  afterEach(async () => {
    for (const w of mounted.splice(0)) {
      const remove = w.find('[data-test="queued-message"] button')
      if (remove.exists()) await remove.trigger('click')
      w.unmount()
    }
  })

  beforeEach(() => {
    vi.clearAllMocks()
    profileService.list.mockResolvedValue(catalog)
    helpersService.status.mockResolvedValue({ available: true, model: 'deepseek-v4.1-flash' })
    dispatcher.getWorkspaceConfig.mockResolvedValue({})
    a.conversationProfile.value = ''
    a.helpersOn.value = false
    a.sceneOn.value = false
    vi.stubGlobal('localStorage', memoryStorage())
    // The app's sidebar is there on a wide screen, with its two places for the chat.
    useSidebarChats().newChat.value = document.createElement('div')
    useSidebarChats().chats.value = document.createElement('div')
    a.loading.value = false
    a.pendingDecision.value = null
    a.setupCards.value = []
    a.draftCards.value = []
    a.panelDraftCards.value = []
    a.watchDraftCards.value = []
    a.boardDraftCards.value = []
    a.scriptDraftCards.value = []
    a.modelBusy.value = null
    a.sseConnected.value = true
    picker.model.value = ''
    active.assistantModel.value = ''
    active.polledWorkspaceId.value = null
    confirm.mockResolvedValue(true)
    commandService.list.mockResolvedValue([])
    commandService.run.mockResolvedValue({ handled: false, reply: '', failed: false })
  })

  // A 401 sends the user to the sign-in page, which has no shell, so the chat is taken down with its draft in the box.
  // Coming back after signing in must give the draft back; one that was sent must not return.
  it('gives back a draft left in the box when the chat was taken down, every time until it is sent', async () => {
    const first = mountChat()
    await flushPromises()
    await first.w.get('textarea').setValue('half a thought I was typing')
    first.w.unmount()

    const back = mountChat()
    await flushPromises()
    expect((back.w.get('textarea').element as HTMLTextAreaElement).value).toBe('half a thought I was typing')
    back.w.unmount()

    const again = mountChat()
    await flushPromises()
    expect((again.w.get('textarea').element as HTMLTextAreaElement).value).toBe('half a thought I was typing')
  })

  it('does not bring back a message that was sent, or a draft that was emptied', async () => {
    const first = mountChat()
    await flushPromises()
    await first.w.get('textarea').setValue('this one is sent')
    await first.w.get('textarea').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    first.w.unmount()

    const back = mountChat()
    await flushPromises()
    expect((back.w.get('textarea').element as HTMLTextAreaElement).value).toBe('')
  })

  it('keeps next steps back while this conversation\'s script build runs, and brings them back when it ends', async () => {
    a.currentSessionId.value = 's1'
    a.nextSteps.value = [{ label: 'Put portainer on a panel', prompt: 'Put portainer on a panel' }]
    a.nextStepsWaiting.value = true
    const Probe = { props: ['nextSteps', 'nextStepsWaiting'], template: '<div data-test="probe" :data-steps="nextSteps.length" :data-waiting="String(nextStepsWaiting)" />', methods: { scrollToBottom() {} } }
    const w = track(mount(AssistantChat, { props: { workspaceId: 'ws' }, global: { stubs: { Icon: true, teleport: true, ChatMessages: Probe } } }))
    await flushPromises()
    expect(w.get('[data-test="probe"]').attributes('data-steps')).toBe('1')
    markBuilding('s1', true)
    await flushPromises()
    expect(w.get('[data-test="probe"]').attributes('data-steps')).toBe('0')
    expect(w.get('[data-test="probe"]').attributes('data-waiting')).toBe('false')
    markBuilding('other', true)
    markBuilding('s1', false)
    await flushPromises()
    expect(w.get('[data-test="probe"]').attributes('data-steps')).toBe('1')
    markBuilding('other', false)
    a.currentSessionId.value = null
    a.nextSteps.value = []
    a.nextStepsWaiting.value = false
  })

  it('states what the assistant is doing, from the real run state', async () => {
    const { status } = mountChat()
    expect(status()).toBe('Ready')
    a.loading.value = true
    await flushPromises()
    expect(status()).toBe('Working')
    a.sseConnected.value = false
    await flushPromises()
    expect(status()).toBe('Reconnecting to the run')
    a.modelBusy.value = 'The local model is busy'
    await flushPromises()
    expect(status()).toBe('Waiting for the model')
    a.pendingDecision.value = { decision_id: 'd1' }
    await flushPromises()
    expect(status()).toBe('Waiting for your approval')
  })

  it('shows a setup card above the message box, and "Not now" asks to drop that card', async () => {
    service_preview_default()
    a.setupCards.value = [{ kind: 'scan_range', target: '10.0.0.0/24', workspace_id: 'ws', key: 'k1', conversationId: 'c' }]
    const { w } = mountChat()
    await flushPromises()
    expect(w.find('[data-test="setup-cards"] [data-test="setup-card"]').exists()).toBe(true)
    await w.get('[data-test="setup-dismiss"]').trigger('click')
    expect(a.dismissSetup).toHaveBeenCalledWith('k1')
  })

  it('shows a draft card above the message box, and "Not now" asks to drop that draft', async () => {
    a.draftCards.value = [{ name: 'nightly-scan', task: 'Scan.', trigger: { type: 'cron', value: '0 2 * * *' }, tools: ['network_scan'], workspace_id: 'ws', key: 'd1', conversationId: 'c' }]
    const { w } = mountChat()
    await flushPromises()
    expect(w.find('[data-test="draft-cards"] [data-test="draft-card"]').exists()).toBe(true)
    await w.get('[data-test="draft-dismiss"]').trigger('click')
    expect(a.dismissDraft).toHaveBeenCalledWith('d1')
  })

  it('shows a proposed panel as text with its tools, and "Not now" asks to drop it', async () => {
    a.panelDraftCards.value = [{ key: 'p1', conversationId: 'c', workspace_id: 'ws', panel: { id: 'tv', title: '<b>TV</b>', pieces: [{ kind: 'number', title: 'Power', tool: 'mcp__nh__query', args: { q: '<img src=x>' } }] } }]
    const { w } = mountChat()
    await flushPromises()
    const card = w.get('[data-test="panel-draft-cards"] [data-test="panel-draft-card"]')
    expect(card.get('[data-test="panel-draft-title"]').text()).toBe('<b>TV</b>')
    expect(card.find('b').exists()).toBe(false)
    expect(card.get('[data-test="panel-draft-pieces"]').text()).toContain('mcp__nh__query')
    expect(card.get('[data-test="panel-draft-args"]').text()).toContain('{"q":"<img src=x>"}')
    expect(card.find('img').exists()).toBe(false)
    await w.get('[data-test="panel-draft-dismiss"]').trigger('click')
    expect(a.dismissPanelDraft).toHaveBeenCalledWith('p1')
  })

  it('shows a proposed watch as text, and "Not now" asks to drop it', async () => {
    a.watchDraftCards.value = [{ key: 'w1', conversationId: 'c', workspace_id: 'ws', now: '84', channels: ['telegram'], watch: { id: 'd', label: '<b>Disk</b>', source: '@core', read: 'machine', field: 'disks.system.used_percent', op: 'above', value: 80, every: 900, enabled: true } }]
    const { w } = mountChat()
    await flushPromises()
    const card = w.get('[data-test="watch-draft-cards"] [data-test="watch-draft-card"]')
    expect(card.get('[data-test="watch-draft-sentence"]').text()).toBe('Tell me when <b>Disk</b> goes above 80%, checked every 15 minutes.')
    expect(card.find('b').exists()).toBe(false)
    await w.get('[data-test="watch-draft-dismiss"]').trigger('click')
    expect(a.dismissWatchDraft).toHaveBeenCalledWith('w1')
  })

  it('shows a proposed board as text, and "Not now" asks to drop it', async () => {
    a.boardDraftCards.value = [{ key: 'b1', conversationId: 'c', workspace_id: 'ws', board: { title: '<i>Net</i>', sections: [{ panels: [{ id: 'a', title: 'Ads', pieces: [{ kind: 'number', title: 'N', tool: 'source__x' }] }] }] } }]
    const { w } = mountChat()
    await flushPromises()
    const card = w.get('[data-test="board-draft-cards"] [data-test="board-draft-card"]')
    expect(card.get('[data-test="board-draft-title"]').text()).toBe('<i>Net</i>')
    expect(card.find('i').exists()).toBe(false)
    await w.get('[data-test="board-draft-dismiss"]').trigger('click')
    expect(a.dismissBoardDraft).toHaveBeenCalledWith('b1')
  })

  // A picked menu line for a draft tool is sent with its tool, so a small model that reads "build a script" as "write code" is told which tool the line is for.
  it('sends the tool of a picked menu line with the message, only for that one send and only while the box still holds the sentence', async () => {
    const { w } = mountChat()
    await flushPromises()
    const sentence = 'Build a script that ranks the 5 largest items in jellyfin and shows them as a list'
    const pick = async (tool?: string) => { w.findComponent(ChatMessages).vm.$emit('useCapability', sentence, tool); await flushPromises() }
    const send = async () => { await w.get('textarea').trigger('keydown', { key: 'Enter' }); await flushPromises() }

    await pick('propose_script_source')
    await send()
    expect(a.sendMessage).toHaveBeenLastCalledWith('ws', sentence, { model: '', profile: '', toolHint: 'propose_script_source' })

    await w.get('textarea').setValue('and now something else')
    await send()
    expect(a.sendMessage).toHaveBeenLastCalledWith('ws', 'and now something else', { model: '', profile: '' })

    await pick('propose_script_source')
    await w.get('textarea').setValue('Rank the biggest items in jellyfin')
    await send()
    expect(a.sendMessage).toHaveBeenLastCalledWith('ws', 'Rank the biggest items in jellyfin', { model: '', profile: '' })

    await pick()
    await send()
    expect(a.sendMessage).toHaveBeenLastCalledWith('ws', sentence, { model: '', profile: '' })
  })

  // The card of a drafted MCP read leaves a message for the workspace's chat. The workspace view is kept alive, so the chat is usually already mounted.
  it('puts a message left by another page in the box of a chat that is already open, after what is typed, and sends it with its tool', async () => {
    const { w } = mountChat()
    await flushPromises()
    await w.get('textarea').setValue('half written')
    stageDraft('ws', 'Build a script over my router source: sum. Change it so that ', 'propose_script_source')
    await flushPromises()
    const box = (w.get('textarea').element as HTMLTextAreaElement).value
    expect(box).toBe('half written\nBuild a script over my router source: sum. Change it so that ')
    await w.get('textarea').setValue(`${box}it ranks them`)
    await w.get('textarea').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(a.sendMessage).toHaveBeenLastCalledWith('ws', expect.stringContaining('Change it so that it ranks them'), { model: '', profile: '', toolHint: 'propose_script_source' })
  })

  it('ignores a message left for another workspace and sends nothing by itself', async () => {
    a.sendMessage.mockClear()
    const { w } = mountChat()
    await flushPromises()
    stageDraft('elsewhere', 'for someone else', 'propose_script_source')
    await flushPromises()
    expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('')
    expect(a.sendMessage).not.toHaveBeenCalled()
  })

  it('retries a failed turn on the model chosen there, for this message only, and leaves the picker alone', async () => {
    const { w } = mountChat()
    await flushPromises()
    w.findComponent(ChatMessages).vm.$emit('retry', 'list my files', 'qwen')
    await flushPromises()
    expect(a.sendMessage).toHaveBeenCalledWith('ws', 'list my files', { model: 'qwen', profile: '' })
    w.findComponent(ChatMessages).vm.$emit('retry', 'list my files')
    await flushPromises()
    expect(a.sendMessage).toHaveBeenLastCalledWith('ws', 'list my files', { model: '', profile: '' })
  })

  it('sends a pressed choice as the next message, never as a command, and leaves a draft in the box', async () => {
    const { w } = mountChat()
    await flushPromises()
    await w.get('textarea').setValue('my draft')
    w.findComponent(ChatMessages).vm.$emit('choose', '/srv/data')
    await flushPromises()
    expect(commandService.run).not.toHaveBeenCalled()
    expect(a.sendMessage).toHaveBeenCalledWith('ws', '/srv/data', expect.anything())
    expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('my draft')
    a.loading.value = true
    w.findComponent(ChatMessages).vm.$emit('choose', '/srv/data')
    expect(a.sendMessage).toHaveBeenCalledTimes(1)
    a.loading.value = false
  })

  it('drops the card when its retry button fills the composer, so it cannot be pressed twice', async () => {
    service_preview_default()
    a.setupCards.value = [{ kind: 'scan_range', target: '10.0.0.0/24', workspace_id: 'ws', key: 'k1', conversationId: 'c' }]
    const { w } = mountChat()
    await flushPromises()
    w.findComponent({ name: 'SetupCard' }).vm.$emit('retry', 'Scan 10.0.0.0/24 again')
    await flushPromises()
    expect(a.dismissSetup).toHaveBeenCalledWith('k1')
  })

  it('names the model a run that was already live is on, and says when the picker names another', async () => {
    // A reload mid-run: this page did not start it, so the server says which model it is on.
    a.loading.value = true
    active.assistantModel.value = 'Inkling 2 Mini'
    active.polledWorkspaceId.value = 'ws'
    const { w, status } = mountChat()
    await flushPromises()
    expect(status()).toContain('Working · Inkling 2 Mini')
    expect(w.find('[data-test="model-note"]').text()).toBe('Qwen3.6 35B A3B applies from your next message.')
    picker.model.value = 'Inkling 2 Mini'
    await flushPromises()
    expect(w.find('[data-test="model-note"]').exists(), 'the picker agrees with the run').toBe(false)
  })

  it('puts New chat and the chats in the sidebar on a wide screen, with no list button and no drawer', async () => {
    const { w, button } = mountChat()
    await flushPromises()
    expect(w.get('[data-test="session-new"]').text()).toBe('New chat')
    expect(w.text()).toContain('Plan the move')
    expect(button(/^show conversations/i)).toBeUndefined()
    expect(w.find('.mobile-drawer').exists()).toBe(false)
    expect(w.find('[data-test="header-new"]').exists()).toBe(false)
    // The page has no close button: the menu leads elsewhere. Only the ask panel closes (tested below).
    expect(button(/^close the assistant$/i)).toBeUndefined()
    await w.get('[data-test="session-new"]').trigger('click')
    expect(a.newSession).toHaveBeenCalled()
  })

  // The owner's report (2026-12-23): deleting every chat left the open one on the page.
  describe('deleting every chat', () => {
    const clearAll = async (w: ReturnType<typeof mountChat>['w']) => {
      await w.get('[data-test="sessions-clear"]').trigger('click')
      await flushPromises()
    }

    it('leaves the open one: the address becomes a new chat', async () => {
      a.currentSessionId.value = 's1'
      a.deleteAllSessions.mockResolvedValue(true)
      const { w } = mountChat()
      await flushPromises()
      await clearAll(w)
      expect(confirm).toHaveBeenCalled()
      expect(a.deleteAllSessions).toHaveBeenCalledWith('ws')
      expect(w.emitted('update:conversationId')?.slice(-1)[0]).toEqual([null])
      a.currentSessionId.value = null
    })

    it('keeps the page as it is when it was not confirmed, or failed', async () => {
      a.currentSessionId.value = 's1'
      const { w } = mountChat()
      await flushPromises()
      confirm.mockResolvedValue(false)
      await clearAll(w)
      expect(a.deleteAllSessions).not.toHaveBeenCalled()
      confirm.mockResolvedValue(true)
      a.deleteAllSessions.mockResolvedValue(false)
      await clearAll(w)
      expect(w.emitted('update:conversationId')?.slice(-1)[0]).not.toEqual([null])
      a.currentSessionId.value = null
    })
  })

  it('titles the open conversation, and says nothing for a new one (the empty chat already does)', async () => {
    const { w } = mountChat()
    const title = () => w.find('[data-test="chat-bar-title"] h2')
    expect(title().exists()).toBe(false)
    a.currentSessionId.value = 's1'
    await flushPromises()
    expect(title().text()).toBe('Plan the move')
    a.currentSessionId.value = null
  })

  describe('as the ask panel', () => {
    beforeEach(() => { a.currentSessionId.value = null })

    function mountPanel() {
      const w = track(mount(AssistantChat, {
        props: { workspaceId: 'ws', variant: 'panel' },
        global: { stubs: { Icon: true, teleport: true, ChatMessages: { template: '<div />', methods: { scrollToBottom() {} } }, GuardrailBanner: true } },
      }))
      const button = (name: RegExp) => w.findAll('button').find((b) => name.test(b.attributes('aria-label') ?? '') || name.test(b.text()))
      return { w, button }
    }

    it('never shows the conversation list as a column, and opens it over the chat', async () => {
      const { w, button } = mountPanel()
      expect(w.text()).not.toContain('Plan the move')
      await button(/^show conversations$/i)!.trigger('click')
      expect(w.find('.mobile-drawer').exists()).toBe(true)
      expect(w.text()).toContain('Plan the move')
    })

    it('closes the list again, and after a new chat', async () => {
      const { w, button } = mountPanel()
      await button(/^show conversations$/i)!.trigger('click')
      await button(/^hide conversations$/i)!.trigger('click')
      expect(w.find('.mobile-drawer').exists()).toBe(false)
      await button(/^show conversations$/i)!.trigger('click')
      await w.get('[data-test="session-new"]').trigger('click')
      expect(w.find('.mobile-drawer').exists()).toBe(false)
    })

    it('offers New in its bar only once a conversation is open', async () => {
      const { w } = mountPanel()
      expect(w.find('[data-test="header-new"]').exists()).toBe(false)
      a.currentSessionId.value = 's1'
      await flushPromises()
      expect(w.find('[data-test="header-new"]').exists()).toBe(true)
      a.currentSessionId.value = null
    })

    it('keeps its header icon-only, and can be closed', async () => {
      a.currentSessionId.value = 's1'
      const { w, button } = mountPanel()
      expect(w.get('[data-test="header-new"]').text()).toBe('')
      await button(/^close the assistant$/i)!.trigger('click')
      expect(w.emitted('close')).toHaveLength(1)
      a.currentSessionId.value = null
    })

    it('puts the cursor in the message on request', async () => {
      const w = track(mount(AssistantChat, {
        props: { workspaceId: 'ws', variant: 'panel' },
        global: { stubs: { Icon: true, teleport: true, ChatMessages: { template: '<div />', methods: { scrollToBottom() {} } }, GuardrailBanner: true } },
        attachTo: document.body,
      }))
      ;(w.vm as unknown as { focusInput: () => void }).focusInput()
      expect(document.activeElement).toBe(w.get('textarea').element)
      w.unmount()
    })
  })

  it('shows nothing while ready (assistive technology still hears it), and the state in words once the chat is busy', async () => {
    const { w } = mountChat()
    expect(w.get('[data-test="chat-status"]').classes()).toContain('sr-only')
    expect(w.get('[data-test="chat-status"]').text()).toBe('Ready')
    a.loading.value = true
    await flushPromises()
    expect(w.get('[data-test="chat-status"]').classes()).not.toContain('sr-only')
    expect(w.get('[data-test="chat-status"]').text()).toBe('Working')
  })

  // The review needs a saved conversation and a finished turn; it is the operator's per-chat control over memory.
  it('offers the Memory review (in the message box) only for a saved conversation that is not running', async () => {
    const { w } = mountChat()
    const openMenu = () => w.get('[data-test="composer-more"] button').trigger('click')
    const reviewButton = () => w.get('[data-test="more-memory"]')
    await openMenu()
    expect(reviewButton().attributes('disabled')).toBeDefined()
    a.currentSessionId.value = 's1'
    await flushPromises()
    expect(reviewButton().attributes('disabled')).toBeUndefined()
    await reviewButton().trigger('click')
    expect(review.start).toHaveBeenCalledTimes(1)
    await openMenu()
    a.loading.value = true
    await flushPromises()
    expect(reviewButton().attributes('disabled')).toBeDefined()
    a.currentSessionId.value = null
  })

  it('deletes a conversation only after confirming', async () => {
    const { w } = mountChat()
    await flushPromises()
    const remove = async () => {
      await w.get('[data-test="session-more"]').trigger('click')
      await w.get('[data-test="session-delete"]').trigger('click')
    }
    confirm.mockResolvedValueOnce(false)
    await remove()
    await flushPromises()
    expect(a.deleteSession).not.toHaveBeenCalled()
    await remove()
    await flushPromises()
    expect(confirm).toHaveBeenLastCalledWith(expect.objectContaining({ type: 'warning' }))
    expect(a.deleteSession).toHaveBeenCalledWith('ws', 's1')
  })

  // A slash command is answered by the backend and never reaches the assistant.
  describe('slash commands', () => {
    async function send(w: ReturnType<typeof mountChat>['w'], text: string) {
      await w.get('textarea').setValue(text)
      await w.get('textarea').trigger('keydown', { key: 'Enter' })
      await flushPromises()
    }

    it('runs a command in code and clears the box', async () => {
      commandService.run.mockResolvedValue({ handled: true, reply: 'Reminder 4 set', failed: false })
      const { w } = mountChat()
      await send(w, '/remind tomorrow 9am call')
      expect(commandService.run).toHaveBeenCalledWith('/remind tomorrow 9am call', 'ws')
      expect(a.sendMessage).not.toHaveBeenCalled()
      expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('')
    })

    it('keeps the text of a refused command so it can be corrected', async () => {
      commandService.run.mockResolvedValue({ handled: true, reply: 'couldn\'t read "blah"', failed: true })
      const { w } = mountChat()
      await send(w, '/remind blah 9am call')
      expect(a.sendMessage).not.toHaveBeenCalled()
      expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('/remind blah 9am call')
    })

    it('sends a turn command\'s question under its agent, with helpers, for this message only', async () => {
      commandService.run.mockResolvedValue({ handled: true, reply: '', failed: false, turn: { message: 'compare Go and Rust', agent: 'research', use_helpers: true } })
      const { w } = mountChat()
      await send(w, '/research compare Go and Rust')
      expect(a.sendMessage).toHaveBeenCalledWith('ws', 'compare Go and Rust', { model: '', profile: '', agent: 'research', useHelpers: true })
      expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('')
    })

    // ADR-0157: /script puts the chat in a job; its follow-ups carry the job until /exit; the chat says it is on.
    it('keeps the job of a /script turn for the follow-ups until /exit', async () => {
      commandService.run.mockResolvedValueOnce({ handled: true, reply: '', failed: false, turn: { message: 'sum the readings', job: 'script' } })
      const { w } = mountChat()
      await send(w, '/script sum the readings')
      expect(a.sendMessage).toHaveBeenLastCalledWith('ws', 'sum the readings', { model: '', profile: '', job: 'script' })
      expect(w.get('[data-test="job-mode"]').text()).toContain('Script mode')
      await send(w, 'make it a percent') // plain text never reaches the command service
      expect(a.sendMessage).toHaveBeenLastCalledWith('ws', 'make it a percent', { model: '', profile: '', job: 'script' })
      commandService.run.mockResolvedValueOnce({ handled: true, reply: 'Back to the full tool list.', failed: false, jobOff: true })
      await send(w, '/exit')
      expect(w.find('[data-test="job-mode"]').exists()).toBe(false)
      await send(w, 'what is the disk use')
      expect(a.sendMessage).toHaveBeenLastCalledWith('ws', 'what is the disk use', { model: '', profile: '' })
    })

    it('offers /script for a typed request to build one, and one press puts it in front of the text', async () => {
      const { w } = mountChat()
      await w.get('textarea').setValue('Build a script over the list read of nodeherder that sums the readings')
      expect(w.get('[data-test="job-suggestion"]').text()).toContain('/script')
      await w.get('[data-test="job-suggestion-use"]').trigger('click')
      expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('/script Build a script over the list read of nodeherder that sums the readings')
      expect(w.find('[data-test="job-suggestion"]').exists(), 'a command is not suggested again').toBe(false)
    })

    it('shows a turn command\'s note and still sends its turn', async () => {
      commandService.run.mockResolvedValue({ handled: true, reply: 'Helpers are off (no Helper model is chosen), so Research answers on its own.', failed: false, turn: { message: 'q', agent: 'research' } })
      const { w } = mountChat()
      await send(w, '/research q')
      expect(a.sendMessage).toHaveBeenCalledWith('ws', 'q', { model: '', profile: '', agent: 'research' })
    })

    it('sends an unknown /word to the assistant as usual', async () => {
      const { w } = mountChat()
      await send(w, '/etc/hosts is odd')
      expect(a.sendMessage).toHaveBeenCalledWith('ws', '/etc/hosts is odd', { model: '', profile: '' })
    })

    it('sends plain text to the assistant without asking the command endpoint', async () => {
      const { w } = mountChat()
      await send(w, 'remind me tomorrow')
      expect(commandService.run).not.toHaveBeenCalled()
      expect(a.sendMessage).toHaveBeenCalledWith('ws', 'remind me tomorrow', { model: '', profile: '' })
    })
  })

  // The profile a message runs under: the workspace's or the default until one is picked, then the picked one.
  describe('run settings', () => {
    const settingsButton = (w: ReturnType<typeof mountChat>['w']) => w.get('[data-test="run-settings"]')

    it('shows the profile a new chat starts with, and marks it as the default', async () => {
      const { w } = mountChat()
      await flushPromises()
      expect(settingsButton(w).get('[data-test="run-profile"]').text()).toBe('General')
      await settingsButton(w).trigger('click')
      const labels = w.findAll('select[aria-label="Agent"] option').map((o) => o.text())
      expect(labels).toEqual(['Builder', 'General (default)', 'Research'])
    })

    it("starts from the workspace's own profile when it has one", async () => {
      dispatcher.getWorkspaceConfig.mockResolvedValue({ assistant_profile: 'builder' })
      const { w } = mountChat()
      await flushPromises()
      expect(settingsButton(w).get('[data-test="run-profile"]').text()).toBe('Builder')
    })

    it('sends nothing about the profile until one is picked, then sends the pick', async () => {
      const { w } = mountChat()
      await flushPromises()
      await settingsButton(w).trigger('click')
      await w.get('select[aria-label="Agent"]').setValue('research')
      expect(a.conversationProfile.value).toBe('research')
      expect(settingsButton(w).get('[data-test="run-profile"]').text()).toBe('Research')

      await w.get('textarea').setValue('find me the changelog')
      await w.get('textarea').trigger('keydown', { key: 'Enter' })
      await flushPromises()
      expect(a.sendMessage).toHaveBeenCalledWith('ws', 'find me the changelog', { model: '', profile: 'research' })
    })

    it('sends useScene with the message only while the 3D scene chip is on', async () => {
      a.sceneOn.value = true
      const { w } = mountChat()
      await flushPromises()
      await w.get('textarea').setValue('a house')
      await w.get('textarea').trigger('keydown', { key: 'Enter' })
      await flushPromises()
      expect(a.sendMessage).toHaveBeenCalledWith('ws', 'a house', expect.objectContaining({ useScene: true }))
    })

    // "Use helpers": sent only when the switch is on, the profile names helpers and the server says they can run.
    describe('helpers', () => {
      const sendWith = async (profile: string, helpers: { available: boolean; model: string }) => {
        helpersService.status.mockResolvedValue(helpers)
        a.conversationProfile.value = profile
        a.helpersOn.value = true
        const { w } = mountChat()
        await flushPromises()
        await w.get('textarea').setValue('compare A and B')
        await w.get('textarea').trigger('keydown', { key: 'Enter' })
        await flushPromises()
        return w
      }

      it('sends the request when on, for a profile with helpers that can run', async () => {
        await sendWith('research', { available: true, model: 'deepseek-v4.1-flash' })
        expect(a.sendMessage).toHaveBeenCalledWith('ws', 'compare A and B', { model: '', profile: 'research', useHelpers: true })
      })

      it('sends nothing about helpers when none can run', async () => {
        await sendWith('research', { available: false, model: '' })
        expect(a.sendMessage).toHaveBeenCalledWith('ws', 'compare A and B', { model: '', profile: 'research' })
      })

      it('sends nothing about helpers for a profile that names none, even with the switch left on', async () => {
        await sendWith('builder', { available: true, model: 'deepseek-v4.1-flash' })
        expect(a.sendMessage).toHaveBeenCalledWith('ws', 'compare A and B', { model: '', profile: 'builder' })
      })

      it('offers the switch in Run settings only for a profile that names helpers', async () => {
        helpersService.status.mockResolvedValue({ available: true, model: 'deepseek-v4.1-flash' })
        a.conversationProfile.value = 'research'
        const { w } = mountChat()
        await flushPromises()
        await settingsButton(w).trigger('click')
        expect(w.text()).toContain('Use helpers for this chat')
        expect(w.text()).toContain('deepseek-v4.1-flash')
        await w.get('select[aria-label="Agent"]').setValue('builder')
        expect(w.text()).not.toContain('Use helpers for this chat')
      })
    })

    it("shows an open conversation's own profile", async () => {
      a.conversationProfile.value = 'builder'
      const { w } = mountChat()
      await flushPromises()
      expect(settingsButton(w).get('[data-test="run-profile"]').text()).toBe('Builder')
    })

    it('stays usable when the conversation names a profile that no longer exists', async () => {
      a.conversationProfile.value = 'deleted-file'
      const { w } = mountChat()
      await flushPromises()
      expect(settingsButton(w).get('[data-test="run-profile"]').text()).toBe('General')
    })

    it('sends no profile for a conversation whose profile no longer exists, so the message is not refused', async () => {
      a.conversationProfile.value = 'deleted-file'
      const { w } = mountChat()
      await flushPromises()
      await w.get('textarea').setValue('carry on')
      await w.get('textarea').trigger('keydown', { key: 'Enter' })
      await flushPromises()
      expect(a.sendMessage).toHaveBeenCalledWith('ws', 'carry on', { model: '', profile: '' })
    })

    it('cannot be changed while a run is going', async () => {
      a.loading.value = true
      const { w } = mountChat()
      await flushPromises()
      expect(settingsButton(w).attributes('disabled')).toBeDefined()
    })
  })

  describe('a message written while a run is going', () => {
    async function queued(text = 'what about Leeds') {
      a.loading.value = true
      a.runToken.value = 1
      const m = mountChat()
      await flushPromises()
      await m.w.get('textarea').setValue(text)
      await m.w.get('textarea').trigger('keydown', { key: 'Enter' })
      await flushPromises()
      return m
    }
    const endRun = async (outcome: RunEnd['outcome']) => {
      a.runEnd.value = { token: 1, outcome }
      // The ending is handled on a promise chain, then the box re-renders: two turns.
      await flushPromises()
      await flushPromises()
    }

    beforeEach(() => {
      a.runEnd.value = null
      a.runToken.value = 0
      vi.spyOn(AssistantService, 'getActiveRuns').mockResolvedValue({ assistant_running: false, automation_running: false, assistant_conversation_id: '' })
    })

    it('re-reads the conversation list when the run ends, so a Failed tag appears', async () => {
      a.refreshSessions.mockClear()
      mountChat()
      await flushPromises()
      a.runEnd.value = { token: 1, outcome: 'failed' }
      await flushPromises()
      expect(a.refreshSessions).toHaveBeenCalledWith('ws')
    })

    it('is queued under the box instead of being sent, and does not cancel the run', async () => {
      const { w } = await queued()
      expect(a.sendMessage).not.toHaveBeenCalled()
      expect(a.cancel).not.toHaveBeenCalled()
      expect(w.get('[data-test="queued-message"]').text()).toContain('what about Leeds')
      expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('')
    })

    it('is sent once when the run completed', async () => {
      await queued()
      a.loading.value = false
      await endRun('completed')
      expect(a.sendMessage).toHaveBeenCalledExactlyOnceWith('ws', 'what about Leeds', { model: '', profile: '' })
    })

    it('goes back to the box, unsent, when the run failed', async () => {
      const { w } = await queued()
      a.loading.value = false
      await endRun('failed')
      expect(a.sendMessage).not.toHaveBeenCalled()
      expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('what about Leeds')
      expect(w.find('[data-test="queued-message"]').exists()).toBe(false)
    })

    it('is not sent if the server still has a run live, even though loading went false', async () => {
      await queued()
      vi.mocked(AssistantService.getActiveRuns).mockResolvedValue({ assistant_running: true, automation_running: false, assistant_conversation_id: 'c1' })
      a.loading.value = false
      await endRun('completed')
      expect(a.sendMessage).not.toHaveBeenCalled()
    })

    it('can be removed, which puts the text back in the box', async () => {
      const { w } = await queued()
      await w.get('[data-test="queued-message"] button').trigger('click')
      expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('what about Leeds')
      expect(w.find('[data-test="queued-message"]').exists()).toBe(false)
    })

    it('asks before a second message replaces the queued one', async () => {
      const { w } = await queued('first')
      confirm.mockResolvedValueOnce(false)
      await w.get('textarea').setValue('second')
      await w.get('textarea').trigger('keydown', { key: 'Enter' })
      await flushPromises()
      expect(w.get('[data-test="queued-message"]').text()).toContain('first')
      confirm.mockResolvedValueOnce(true)
      await w.get('textarea').trigger('keydown', { key: 'Enter' })
      await flushPromises()
      expect(w.get('[data-test="queued-message"]').text()).toContain('second')
    })
  })
})
