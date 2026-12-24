<script setup lang="ts">
import { ref, watch, computed, inject, nextTick, onMounted, onBeforeUnmount, provide, toRef } from "vue";
import { usePinCanvas } from "../../../composables/canvas/usePinCanvas";
import { CANVAS_PIN, CANVAS_SAVE } from "../../../constants/canvas";
import { useSaveCanvas } from "../../../composables/canvas/useSaveCanvas";
import { useAssistant } from "../../../composables/assistant/useAssistant";
import { useMessageQueue } from "../../../composables/assistant/useMessageQueue";
import { peekDraft, stagedDrafts, stashDraft, takeStaged } from "../../../composables/assistant/useComposerDraft";
import { useMemoryReview } from "../../../composables/memory/useMemoryReview";
import { useRouter } from "vue-router";
import { AUTOMATE_FAILED_CHAT } from "../../../constants/capabilities";
import { useChatAutomation } from "../../../composables/assistant/useChatAutomation";
import { useChatGoal } from "../../../composables/assistant/useChatGoal";
import { toAutomationNew, toReminders } from "../../../router/routes";
import { useToast } from "../../../composables/useToast";
import MemoryReviewDialog from "../memory/MemoryReviewDialog.vue";
import { AssistantService } from "../../../services/assistant/assistantService";
import { MemoryService } from "../../../services/memory/memoryService";
import type { MemoryRef } from "../../../types/assistant";
import { CommandService } from "../../../services/commands/commandService";
import { suggestJob } from "../../../utils/assistant/jobSuggestion";
import type { CommandTurn } from "../../../types/commands";
import { groupTurns } from "../../../utils/message/turnGrouper";
import { useResponsiveLayout } from "../../../composables/ui/useResponsiveLayout";
import GuardrailBanner from "../../../components/common/chat/GuardrailBanner.vue";
import ConfirmDialog from "../../../components/ui/ConfirmDialog.vue";
import {
  MODEL_BUSY_CANCEL_LABEL,
  MODEL_BUSY_DIALOG_MESSAGE,
  MODEL_BUSY_DIALOG_TITLE,
  MODEL_BUSY_WAIT_LABEL,
} from "../../../constants/labels";
import ChatSessionList from "./ChatSessionList.vue";
import ChatDrawer from "./ChatDrawer.vue";
import HomeIdeas from "./HomeIdeas.vue";
import ChatMessages from "./ChatMessages.vue";
import ChatInput from "./ChatInput.vue";
import CapabilitySheet from "./CapabilitySheet.vue";
import SetupCard from "./SetupCard.vue";
import FolderSetupCard from "./FolderSetupCard.vue";
import DraftCard from "./DraftCard.vue";
import PanelDraftCard from "./PanelDraftCard.vue";
import WatchDraftCard from "./WatchDraftCard.vue";
import BoardDraftCard from "./BoardDraftCard.vue";
import ScriptDraftCard from "./ScriptDraftCard.vue";
import WidgetDraftCard from "./WidgetDraftCard.vue";
import McpReadDraftCard from "./McpReadDraftCard.vue";
import SourceDraftCard from "./SourceDraftCard.vue";
import PlacesMapCard from "./PlacesMapCard.vue";
import { isBuilding } from "../../../utils/assistant/buildingSessions";
import { useCapabilityPanel } from "../../../composables/assistant/useCapabilityPanel";
import { useAssistantModel } from "../../../composables/assistant/useAssistantModel";
import { runningActivitySnapshot } from "../../../composables/assistant/useRunningActivity";
import { useProfiles } from "../../../composables/assistant/useProfiles";
import { useHelpers } from "../../../composables/assistant/useHelpers";
import { useWorkspaceProfile } from "../../../composables/assistant/useWorkspaceProfile";
import { defaultProfile, profileOptions } from "../../../utils/assistant/profileChoice";
import RunSettings from "./RunSettings.vue";
import BaseButton from "../../common/buttons/BaseButton.vue";
import HostStats from "../../layout/HostStats.vue";
import { useConfirm } from "../../../composables/ui/useConfirm";
import { usePinnedSessions } from "../../../composables/assistant/usePinnedSessions";
import type { StatusState } from "../../../types/ui";
import { useTurnInset } from "../../../composables/ui/useTurnInset";
import { useSidebarChats } from "../../../composables/ui/useSidebarChats";
import { useHeaderSections } from "../../../composables/ui/useHeaderSections";
import { trapTab } from "../../../utils/ui/keepFocusInside";
import { NAV_BADGES } from "../../../constants/shellInjection";
import { useExpandedSegments } from "../../../composables/ui/useExpandedSegments";

const props = defineProps<{
  workspaceId: string;
  // The conversation addressed by the route (/workspaces/:ws/assistant/:id);
  // null for a new chat. The chat reports its own session changes back through
  // update:conversationId so the URL always names what is on screen.
  conversationId?: string | null;
  // `panel` is the narrow ask panel on any page: the conversation list is always
  // an overlay inside it (never a column) and nothing is persisted for it.
  variant?: "page" | "panel";
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "update:conversationId", id: string | null): void;
}>();

// A canvas in an answer can be pinned to the dashboard: the answer's viewer asks, and the file goes to this chat's workspace.
provide(CANVAS_PIN, usePinCanvas(() => props.workspaceId).pin);
provide(CANVAS_SAVE, useSaveCanvas(() => props.workspaceId).save);

// Where the chats are (ADR-0168): on a wide screen in the app's sidebar; everywhere else (a phone, a tablet, the narrow ask panel) a drawer over the chat.
const { breakpoint, isMobile: belowDesktop } = useResponsiveLayout();
const isMobile = computed(() => breakpoint.value === "base");
const inSidebar = computed(() => props.variant !== "panel" && !belowDesktop.value);
const { newChat: newChatPlace, chats: chatsPlace, rail } = useSidebarChats();
const { target: headerPlace } = useHeaderSections();
// A narrow chat: a phone or the ask panel. The message box stays at the bottom of a new chat there, with the examples above it.
const compact = computed(() => props.variant === "panel" || isMobile.value);

const {
  loading, runToken, runEnd, messages, sessions, currentSessionId, pendingDecision, submitDecision, setupCards, dismissSetup, draftCards, dismissDraft, markDraftSaved, panelDraftCards, dismissPanelDraft, markPanelDraftAdded, watchDraftCards, dismissWatchDraft, markWatchDraftStarted, boardDraftCards, dismissBoardDraft, markBoardDraftAdded, widgetDraftCards, dismissWidgetDraft, markWidgetDraftAdded, rebuildWidgetDraft, retryWidgetDraft, undoWidgetDraftChange, scriptDraftCards, mcpReadDraftCards, dismissMcpReadDraft, markMcpReadDraftSaved, dismissScriptDraft, markScriptDraftAdded, markScriptDraftPlaced, markScriptDraftReplaced, sourceDraftCards, dismissSourceDraft, placesMapCards, dismissPlacesMap, nextSteps, nextStepsWaiting,
  thinking, liveReasoning, paused, phase, modelBusy, dismissModelBusy,
  fetchSessions, refreshSessions, loadSession, newSession, openWorkspace, sendMessage, deleteSession,
  deleteSessionsByIds, deleteAllSessions, cancelSession, cancel,
  liveEvents, sseConnected, conversationProfile, helpersOn, sceneOn,
} = useAssistant();
// Next steps wait while this conversation's script build runs: the saved script is what they would build on, and a step sent now would start a second turn beside the build.
const scriptBuilding = computed(() => !!currentSessionId.value && isBuilding(currentSessionId.value));
// What the next message runs with. The model is remembered per browser (empty = the primary). The profile belongs to
// the conversation: a new chat starts with the workspace's (else the default for chats) until one is picked here, and
// nothing is sent while none was, so a conversation keeps the profile it already has.
const { model, options: modelOptions, primary: primaryModel } = useAssistantModel();
const { profiles } = useProfiles();
const { profile: workspaceProfile } = useWorkspaceProfile(toRef(props, "workspaceId"));
const startProfile = computed(() => defaultProfile(profiles.value, "assistant", workspaceProfile.value));
const profileChoices = computed(() => profileOptions(profiles.value, "assistant", workspaceProfile.value));
// A conversation whose profile no longer exists (a deleted file) shows the starting one, so the control stays usable.
const shownProfile = computed(() => profiles.value.find((p) => p.id === conversationProfile.value) ?? startProfile.value);
// Only a profile the catalog knows is sent: a conversation that names a deleted one is not refused (the server skips
// an id it no longer has and applies the next level).
const profileToSend = computed(() => (profiles.value.some((p) => p.id === conversationProfile.value) ? conversationProfile.value : ""));
const profileChoice = computed({
  get: () => shownProfile.value?.id ?? "",
  set: (id: string) => { conversationProfile.value = id; },
});
// "Use helpers": offered for a profile that names helpers, and asked of the server only when the switch is on and the
// server says helpers can run (a cloud helper model is set up). The switch lasts for the open conversation.
const { status: helpersStatus, refresh: refreshHelpers } = useHelpers();
const helpersShown = computed(() => (shownProfile.value?.delegates?.length ?? 0) > 0);
const helpersToSend = computed(() => helpersOn.value && helpersShown.value && helpersStatus.value.available);
const runSettings = computed(() => ({
  helpersShown: helpersShown.value,
  helpersAvailable: helpersStatus.value.available,
  helpersModel: helpersStatus.value.model,
  helpersProblem: helpersStatus.value.problem,
  profileOptions: profileChoices.value,
  modelOptions: modelOptions.value,
  profileName: shownProfile.value?.name ?? "",
  profileSummary: shownProfile.value?.summary ?? "",
  disabled: loading.value,
}));
const { confirm } = useConfirm();
const { forget: forgetPins } = usePinnedSessions(() => props.workspaceId);

// "Review for memories": the model proposes facts from this conversation, the operator ticks what to keep.
const toast = useToast();
const {
  open: reviewOpen, loading: reviewLoading, saving: reviewSaving, error: reviewError, items: reviewItems,
  selectedCount: reviewSelected, start: startReview, toggle: toggleReviewItem, save: saveReview, close: closeReview,
} = useMemoryReview(toRef(props, "workspaceId"), currentSessionId);
const router = useRouter();
const currentSessionFailed = computed(() => !!sessions.value.find((s) => s.id === currentSessionId.value)?.failed);
const { drafting: automationDrafting, start: startAutomation } = useChatAutomation(
  toRef(props, "workspaceId"),
  currentSessionId,
  (workspace, draft) => void router.push(toAutomationNew({ workspace, draft })),
  (message) => toast.error(message),
);
const { drafting: goalDrafting, start: startGoal } = useChatGoal(
  toRef(props, "workspaceId"),
  currentSessionId,
  (goal) => void router.push(toReminders(undefined, goal)),
  (message) => toast.error(message),
);
const handleSaveReview = async () => {
  const saved = await saveReview();
  if (saved > 0) toast.success(saved === 1 ? "Saved 1 memory" : `Saved ${saved} memories`);
};

// The dot beside the words that say what the chat is doing.
const STATUS_DOT: Partial<Record<StatusState, string>> = { running: "bg-state-live", queued: "bg-state-queued", error: "bg-state-error" };
// The thin status strip (plan D14): what the assistant is doing, from the real
// run state — never a fixed "online".
const status = computed<{ state: StatusState; label: string }>(() => {
  if (pendingDecision.value) return { state: "running", label: "Waiting for your approval" };
  if (modelBusy.value) return { state: "queued", label: "Waiting for the model" };
  if (loading.value && !sseConnected.value) return { state: "error", label: "Reconnecting to the run" };
  if (loading.value) return { state: "running", label: liveRunModel.value ? `Working · ${liveRunModel.value}` : "Working" };
  return { state: "neutral", label: "Ready" };
});

// What was in the box when the chat was last taken down (a 401 and a trip to the sign-in page) comes back with it.
const inputMessage = ref(peekDraft(props.workspaceId));
onBeforeUnmount(() => stashDraft(props.workspaceId, inputMessage.value));
// Text given back to the box (a queued message that could not be sent, a refused command); a draft already in the box
// is kept, with the returned text after it.
const restoreDraft = (text: string) => {
  inputMessage.value = inputMessage.value.trim() ? `${inputMessage.value}\n\n${text}` : text;
};
// A message written while a run is going waits behind it (useMessageQueue) and goes back to the box as a draft when it
// cannot be sent.
const messageQueue = useMessageQueue({
  runToken, runEnd, loading,
  conversation: currentSessionId,
  workspaceId: () => props.workspaceId,
  send: (text, queuedModel) => submitText(text, queuedModel),
  restoreDraft,
});
// The model the live run is on. A run keeps it whatever the picker says after. This page knows it when it started the run (the picker's
// value then, "" = the primary); after a reload or on another device it comes from the server's active-runs answer.
const { assistantModel: serverRunModel, polledWorkspaceId } = runningActivitySnapshot();
const startedHere = ref<string | null>(null);
watch(loading, (running) => { if (!running) startedHere.value = null; });
// A run has ended, well or not: re-read the list so it shows how (a failed turn is tagged Failed in it).
watch(runEnd, () => { void refreshSessions(props.workspaceId); });
const liveRunModel = computed(() => {
  if (!loading.value) return "";
  if (startedHere.value !== null) return startedHere.value || primaryModel.value;
  return polledWorkspaceId.value === props.workspaceId ? serverRunModel.value : "";
});
const pickedModel = computed(() => model.value || primaryModel.value);
const modelNote = computed(() =>
  liveRunModel.value && pickedModel.value && liveRunModel.value !== pickedModel.value ? `${pickedModel.value} applies from your next message.` : "",
);
const queuedText = computed(() => messageQueue.queued.value?.text ?? null);
const UNTITLED_CONVERSATION = "Conversation";
const drawerOpen = ref(false);
watch(inSidebar, (now) => { if (now) drawerOpen.value = false; });
const isFreshConversation = computed(() => !currentSessionId.value && messages.value.length === 0);
const NEW_CHAT_TITLE = "New chat";
const conversationTitle = computed(() => sessions.value.find((s) => s.id === currentSessionId.value)?.snippet || UNTITLED_CONVERSATION);
const inboundCount = ref(0);
// The phone's bar has no bell and no tab bar: its menu button carries what waits, here and on the other pages.
const navBadges = inject(NAV_BADGES, ref({}));
const waiting = computed(() => inboundCount.value > 0 || (isMobile.value && props.variant !== "panel" && Object.values(navBadges.value).some((n) => !!n)));
const settingsOpen = ref(false);
const settingsLabel = computed(() => (shownProfile.value ? `${shownProfile.value.name}${pickedModel.value ? ` · ${pickedModel.value}` : ""}` : ""));
const chatMessagesRef = ref<InstanceType<typeof ChatMessages> | null>(null);
const chatInputRef = ref<InstanceType<typeof ChatInput> | null>(null);
// The ask panel puts the cursor in the message when it opens.
// A sentence from another page (a card's Fix button, through the ask panel) goes in the box after any draft; it is never sent for the owner.
defineExpose({
  focusInput: () => chatInputRef.value?.focus(),
  useText: (text: string) => {
    restoreDraft(text);
    chatInputRef.value?.focus();
  },
});

function forceScrollToBottom() {
  chatMessagesRef.value?.scrollToBottom("smooth");
}

// scrollToLatest waits for the DOM to reflect the latest state change, then
// scrolls to the bottom. Shared by the send path and session loading so the
// scroll-after-render dance lives in one place.
async function scrollToLatest() {
  await nextTick();
  forceScrollToBottom();
}

// launchRun is the single send path shared by the input box (handleSend) and
// the retry button (handleRetry): collapse every turn's work section (so a
// stale errored/cancelled bubble from a previous run cannot stay expanded and
// bleed the new run's live reasoning into it), send, then scroll to the new
// output after the DOM updates. A turn command's turn brings its own agent and
// helpers, for this message only; the model and the conversation's profile stay.
// The job this chat is in (ADR-0157): a /script, /panel, /widget or /create turn starts it, every later message of the chat carries it until /exit, a new chat or
// another conversation. It decides which tool schemas the backend sends whole; it adds no tool and changes no permission.
const activeJob = ref<string | null>(null);
const JOB_LABELS: Record<string, string> = { script: "Script", panel: "Panel", widget: "Widget", create: "Create" };
// A typed request to build something is offered the command that gives the chat the building tools in full; one press puts it in front of the text.
const suggestedJob = computed(() => (activeJob.value ? null : suggestJob(inputMessage.value)));
const useSuggestedJob = () => {
  if (suggestedJob.value) inputMessage.value = `/${suggestedJob.value} ${inputMessage.value.trim()}`;
};
watch(currentSessionId, (now, before) => {
  if (now === null || (before !== null && now !== before)) activeJob.value = null; // null -> id is the chat's own first message, which keeps its job
});
async function launchRun(text: string, turn?: CommandTurn, modelOverride?: string, toolHint?: string) {
  if (turn?.job) activeJob.value = turn.job;
  collapseAllInsets();
  startedHere.value = modelOverride ?? model.value;
  const helpers = turn ? turn.use_helpers === true : helpersToSend.value;
  await sendMessage(props.workspaceId, text, {
    model: modelOverride ?? model.value, profile: profileToSend.value, ...(turn?.agent ? { agent: turn.agent } : {}), ...(helpers && { useHelpers: true }), ...(sceneOn.value && { useScene: true }), ...(toolHint && { toolHint }), ...(activeJob.value && { job: activeJob.value }),
  });
  await scrollToLatest();
}

const currentSessionRunning = computed(() =>
  currentSessionId.value != null && sessions.value.some(s => s.id === currentSessionId.value && s.running)
)

watch(drawerOpen, (open) => {
  if (open) inboundCount.value = 0
})

// Watches the liveEvents array length (O(1)) instead of deep-walking the whole
// unbounded history on every SSE append (O(n) per event, O(n²) over a long
// stream — the audit's flagged hot path). The callback only reads the last
// element, so the deep traversal was pure waste.
watch(() => liveEvents.value.length, () => {
  const last = liveEvents.value[liveEvents.value.length - 1]
  if (!inSidebar.value && last && (last.payload as any)?.inbound) {
    inboundCount.value++
  }
})

const turns = computed(() => {
  return groupTurns(messages.value)
})
const { insetCollapsed, isInsetCollapsed, toggleInset, collapseAllInsets, resetInsets } = useTurnInset(phase, turns);
const { expandedSegments, isSegExpanded, toggleSegment } = useExpandedSegments();

onMounted(() => {
  void refreshHelpers(); // the Helper model may have been changed in Settings since the chat was last open
  messageQueue.reclaim();
  if (props.workspaceId) void initWorkspace().then(() => messageQueue.reclaim());
});
watch(() => props.workspaceId, () => initWorkspace());

const initWorkspace = async () => {
  resetInsets();
  await openWorkspace(props.workspaceId, props.conversationId ?? null);
  if (props.conversationId) await settleLoadedSession();
};

// Route → chat: a deep link or back/forward to another conversation loads it.
watch(() => props.conversationId, (id) => {
  if (id && id !== currentSessionId.value) void handleLoadSession(id);
});
// Chat → route: a newly created session (first send) or one picked from the
// session list becomes the URL. Clearing is reported by the handlers that clear.
watch(currentSessionId, (id) => {
  if (id && id !== props.conversationId) emit("update:conversationId", id);
});
const forgetConversation = (removed: string[]) => {
  forgetPins(removed);
  if (props.conversationId && removed.includes(props.conversationId)) emit("update:conversationId", null);
};

const titleOf = (id: string) => sessions.value.find((s) => s.id === id)?.snippet || "this conversation";
const confirmDelete = (title: string, message: string) =>
  confirm({ title, message, type: "warning", confirmText: "Delete" });

  const handleNewChat = async () => {
    drawerOpen.value = false;
    newSession();
    emit("update:conversationId", null);
    resetInsets();
    await fetchSessions(props.workspaceId);
    await nextTick();
    if (!isMobile.value) chatInputRef.value?.focus();
  };

  // A slash command is answered by the backend without the assistant. Text that is not a command (or an unknown
  // /word) goes to the assistant as usual; a refused command keeps its text so it can be corrected. A turn command
  // (/research, /agent) answers with the turn to send instead, after its note when it has one.
  type CommandOutcome = { kind: "done" | "refused" | "none" } | { kind: "turn"; turn: CommandTurn };
  const runCommand = async (text: string): Promise<CommandOutcome> => {
    let result;
    try {
      result = await CommandService.run(text, props.workspaceId);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "The command could not be run");
      return { kind: "refused" };
    }
    if (!result.handled) return { kind: "none" };
    if (result.failed) {
      toast.error(result.reply);
      return { kind: "refused" };
    }
    if (result.turn) {
      if (result.reply) toast.warn(result.reply);
      return { kind: "turn", turn: result.turn };
    }
    if (result.jobOff) activeJob.value = null;
    toast.success(result.reply);
    return { kind: "done" };
  };

  // What the assistant can do here: the home screen's button, the + menu and /can all open this one sheet. /can typed in
  // the web chat opens it instead of printing the list into a toast; a connector chat gets the same list as text from the command.
  // It is fetched only while the home screen (an empty, idle chat) or the sheet shows it, and again each time either appears.
  const capabilitiesOpen = ref(false);
  const homeShown = computed(() => messages.value.length === 0 && !loading.value);
  const { panel: capabilityPanel, loading: capabilityLoading, error: capabilityError, load: loadCapabilities } = useCapabilityPanel(
    toRef(props, "workspaceId"),
    computed(() => capabilitiesOpen.value || homeShown.value),
    computed(() => shownProfile.value?.id ?? ""),
  );
  const openCapabilities = () => {
    // The home screen already asked; opening the sheet over it asks again, since a grant may have been made since.
    if (homeShown.value) void loadCapabilities();
    capabilitiesOpen.value = true;
  };
  // A capability line was chosen: its sentence goes in the message box, never straight to the assistant, so the owner reads it and presses
  // Enter or finishes it. A draft already typed is kept: the sentence goes after it on a new line.
  const useCapability = (text: string, tool?: string) => {
    pickedTool = tool ? { tool, text } : null;
    inputMessage.value = inputMessage.value.trim() ? `${inputMessage.value.trimEnd()}\n${text}` : text;
    capabilitiesOpen.value = false;
    void nextTick(() => chatInputRef.value?.focus());
  };
  // The draft tool of the menu line just picked, kept only while the box still holds that sentence: an edited or replaced sentence is the
  // owner's own request and goes without the hint. Taken (and cleared) by the one send, so it never reaches a later message or a queued one.
  let pickedTool: { tool: string; text: string } | null = null;
  const takePickedTool = (sent: string) => {
    const picked = pickedTool;
    pickedTool = null;
    return picked && sent.includes(picked.text) ? picked.tool : undefined;
  };
  // A message another page left for this chat (the card of a drafted MCP read) goes in the box like a picked capability line: after any draft already
  // there, with its tool named for the one send, and never sent by itself. The chat may already be mounted (the workspace view is kept alive).
  watch(() => stagedDrafts.value[props.workspaceId], () => {
    const staged = takeStaged(props.workspaceId);
    if (staged) useCapability(staged.text, staged.tool);
  }, { immediate: true });
  const CAPABILITIES_COMMAND = /^\/can\s*$/i;

  // The one way a written message is acted on: a command is answered by the backend, anything else starts a run. A
  // refused command is given back to the box so it can be corrected.
  async function submitText(text: string, modelOverride?: string, toolHint?: string) {
    if (CAPABILITIES_COMMAND.test(text)) {
      openCapabilities();
      return;
    }
    const command: CommandOutcome = text.startsWith("/") ? await runCommand(text) : { kind: "none" };
    if (command.kind === "refused") restoreDraft(text);
    else if (command.kind === "turn") await launchRun(command.turn.message, command.turn, modelOverride, toolHint);
    else if (command.kind === "none") await launchRun(text, undefined, modelOverride, toolHint);
  }

  const handleSend = async () => {
    const text = inputMessage.value.trim();
    if (!text) return;
    const toolHint = takePickedTool(text);
    if (loading.value) {
      await queueBehindRun(text);
      return;
    }
    inputMessage.value = "";
    await submitText(text, undefined, toolHint);
  };

  // Sending would replace the live run, so the message is queued behind it. One message waits: a second asks first.
  const queueBehindRun = async (text: string) => {
    if (queuedText.value !== null && !(await confirm({ title: "Replace the queued message?", message: `“${queuedText.value}” has not been sent yet.`, type: "warning", confirmText: "Replace" }))) return;
    if (messageQueue.enqueue(text, model.value)) {
      inputMessage.value = "";
      return;
    }
    // The run ended while asking: there is nothing to wait behind.
    inputMessage.value = "";
    await submitText(text);
  };

// "Try again" re-sends the message; with a model chosen on the failed turn it runs on that one, this time only.
const handleRetry = (text: string, retryModel?: string) => {
  void launchRun(text, undefined, retryModel);
};

// A press on one of the assistant's own choices is the owner's answer. It goes straight to the assistant, so a choice such as a path that
// starts with "/" is never read as a command. A draft in the box stays there.
const handleChoice = (choice: string) => {
  if (!loading.value) void launchRun(choice);
};

// Undo on "Remembered": the entries the turn created are deleted where they live (a delete of one already gone succeeds).
const undoMemory = async (refs: MemoryRef[]) => {
  await Promise.all(refs.map((ref) => MemoryService.delete(ref.workspace, ref.id)));
};

// A busy local model means the run is waiting (see useMessageBuilder's
// modelBusy): offer Wait (keep waiting) or Cancel (abort the run). The dialog's
// close sets modelBusy to null via the v-model setter, which is the Wait action.
const showModelBusy = computed({
  get: () => modelBusy.value !== null,
  set: (value: boolean) => {
    if (!value) dismissModelBusy();
  },
});
const modelBusyMessage = computed(() => modelBusy.value ?? "");
const handleModelBusyCancel = () => {
  dismissModelBusy();
  void cancel();
};

  // The view settles after a conversation is loaded: finished turns collapse,
  // the latest is in view, and the mobile sidebar gets out of the way.
  const settleLoadedSession = async () => {
    collapseAllInsets();
    await nextTick();
    chatMessagesRef.value?.settleAtBottom();
    drawerOpen.value = false;
  };

  const handleLoadSession = async (sessionId: string) => {
    resetInsets();
    await loadSession(props.workspaceId, sessionId);
    await settleLoadedSession();
  };

const handleDeleteSession = async (sessionId: string) => {
  if (!(await confirmDelete(`Delete “${titleOf(sessionId)}”?`, "The conversation and its history are removed from this workspace."))) return;
  await deleteSession(props.workspaceId, sessionId);
  forgetConversation([sessionId]);
};

const handleCancelSession = async (sessionId: string) => {
  await cancelSession(props.workspaceId, sessionId)
}

const handleRenameSession = async (sessionId: string, title: string) => {
  try {
    await AssistantService.renameSession(props.workspaceId, sessionId, title);
    await fetchSessions(props.workspaceId);
  } catch (err) {
    console.error("Failed to rename session", err);
  }
};

const handleClearAll = async () => {
  if (!(await confirmDelete("Delete every conversation?", `All ${sessions.value.length} conversations in ${props.workspaceId} are removed, and a run that is going is stopped. This cannot be undone.`))) return;
  const removed = sessions.value.map((s) => s.id);
  if (!(await deleteAllSessions(props.workspaceId))) return;
  // The open conversation is gone with the rest: the page is a new chat, at the new chat's address.
  resetInsets();
  forgetPins(removed);
  drawerOpen.value = false;
  emit("update:conversationId", null);
};

const handleDeleteGroup = async (ids: string[]) => {
  if (!(await confirmDelete(`Delete ${ids.length} conversations?`, "Every conversation in this group is removed. This cannot be undone."))) return;
  await deleteSessionsByIds(props.workspaceId, ids);
  forgetConversation(ids);
};

const listEvents = {
  load: handleLoadSession,
  delete: handleDeleteSession,
  rename: handleRenameSession,
  cancel: handleCancelSession,
  "clear-all": handleClearAll,
  "delete-group": handleDeleteGroup,
};
</script>

<template>
  <div class="assistant-shell">
    <!-- A wide screen: New chat and the chats, in the app's sidebar. -->
    <template v-if="inSidebar">
      <Teleport v-if="newChatPlace" :to="newChatPlace">
        <BaseButton data-test="session-new" variant="ghost" icon="edit" :icon-only="rail" label="New chat" :class-name="rail ? 'new-chat new-chat--rail' : 'new-chat'" @click="handleNewChat">New chat</BaseButton>
      </Teleport>
      <Teleport v-if="chatsPlace" :to="chatsPlace">
        <ChatSessionList :sessions="sessions" :current-session-id="currentSessionId" :workspace-id="workspaceId" v-on="listEvents" />
      </Teleport>
    </template>

    <!-- Everywhere else: a drawer over the chat. On a phone it is the page's whole menu. -->
    <template v-else>
      <Transition name="drawer">
        <div v-if="drawerOpen" class="mobile-drawer" @click.stop>
          <ChatDrawer v-if="isMobile && variant !== 'panel'" title="Menu" @close="drawerOpen = false">
            <template #newChat><BaseButton data-test="session-new" variant="ghost" icon="edit" class-name="new-chat" @click="handleNewChat">New chat</BaseButton></template>
            <ChatSessionList :sessions="sessions" :current-session-id="currentSessionId" :workspace-id="workspaceId" v-on="listEvents" />
          </ChatDrawer>
          <div v-else role="dialog" aria-modal="true" aria-label="Chats" class="flex h-full flex-col bg-surface-raised p-2" @keydown.escape.stop="drawerOpen = false" @keydown.tab="trapTab">
            <span class="flex flex-none items-center gap-1">
              <span class="min-w-0 flex-1"><BaseButton data-test="session-new" variant="ghost" icon="edit" class-name="new-chat" @click="handleNewChat">New chat</BaseButton></span>
              <BaseButton variant="ghost" icon="close" icon-only label="Hide conversations" @click="drawerOpen = false" />
            </span>
            <ChatSessionList class="min-h-0 flex-1" :sessions="sessions" :current-session-id="currentSessionId" :workspace-id="workspaceId" v-on="listEvents" />
          </div>
        </div>
      </Transition>
      <Transition name="fade">
        <div v-if="drawerOpen" class="mobile-backdrop" @click="drawerOpen = false" />
      </Transition>
    </template>

    <div class="chat-area" :class="{ 'is-home': homeShown && !compact }">
      <!-- A wide screen names the chat in the app's header strip, so the page is one bar high. -->
      <Teleport :to="headerPlace" :disabled="!inSidebar || !headerPlace">
        <div class="chat-header" :class="{ 'chat-header--strip': inSidebar }">
          <span v-if="!inSidebar" class="relative flex-none">
            <BaseButton variant="ghost" size="lg" icon="menu" icon-only :label="waiting ? 'Show conversations, something is new' : 'Show conversations'" aria-haspopup="dialog" :aria-expanded="drawerOpen" @click="drawerOpen = true" />
            <span v-if="waiting" class="badge-dot" data-test="menu-dot" aria-hidden="true" />
          </span>
          <div class="chat-title" data-test="chat-bar-title">
            <h2 v-if="!isFreshConversation || !inSidebar" class="m-0 min-w-0 max-w-full truncate font-sans text-[length:var(--text-body)] font-medium text-primary">{{ isFreshConversation ? NEW_CHAT_TITLE : conversationTitle }}</h2>
            <!-- A ready chat shows nothing (assistive technology still hears "Ready"); the state shows only while the chat is doing something. -->
            <span data-test="chat-status" role="status" :class="status.state === 'neutral' ? 'sr-only' : 'chat-status'">
              <span aria-hidden="true" class="h-1.5 w-1.5 flex-none rounded-full" :class="STATUS_DOT[status.state]"></span><span class="truncate">{{ status.label }}</span>
            </span>
          </div>
          <span v-if="!inSidebar" class="flex flex-none items-center">
            <!-- A phone's chat has no strip above it, so the machine's figures open from here. -->
            <HostStats v-if="isMobile && variant !== 'panel'" always />
            <BaseButton v-if="!isFreshConversation" data-test="header-new" variant="ghost" size="lg" icon="edit" icon-only label="New chat" @click="handleNewChat" />
            <span v-else-if="variant !== 'panel'" class="w-9 max-sm:w-11" aria-hidden="true"></span>
            <!-- Only the ask panel closes: the Assistant page is left through the menu. -->
            <BaseButton v-if="variant === 'panel'" variant="ghost" size="lg" icon="close" icon-only label="Close the assistant" @click="emit('close')" />
          </span>
        </div>
      </Teleport>

      <div v-if="pendingDecision" class="guardrail-banner-wrapper">
        <GuardrailBanner :decision="pendingDecision" :submit="submitDecision" />
      </div>

      <p v-if="messages.length === 0 && currentSessionRunning && !loading" role="status" class="chat-processing-banner">
        This conversation is running — its output appears as it arrives.
      </p>

      <ChatMessages
        ref="chatMessagesRef"
        :messages="messages"
        :turns="turns"
        :loading="loading"
        :thinking="thinking"
        :live-reasoning="liveReasoning"
        :paused="paused"
        :panel="capabilityPanel"
        :compact="compact"
        :next-steps="scriptBuilding ? [] : nextSteps"
        :next-steps-waiting="scriptBuilding ? false : nextStepsWaiting"
        :turns-collapsed="insetCollapsed"
        :expanded-segments="expandedSegments"
        :is-inset-collapsed="isInsetCollapsed"
        :is-seg-expanded="isSegExpanded"
        :phase="phase"
        :retry-models="modelOptions"
        :undo-memory="undoMemory"
        @retry="handleRetry"
        @choose="handleChoice"
        @open-capabilities="openCapabilities"
        @use-capability="useCapability"
        @toggle-inset="toggleInset"
        @toggle-segment="toggleSegment"
      >
        <template #after-turns>
          <div v-if="mcpReadDraftCards.length" class="flex flex-col gap-2" data-test="mcp-read-draft-cards">
            <McpReadDraftCard v-for="card in mcpReadDraftCards" :key="card.key" :card="card" @dismiss="dismissMcpReadDraft(card.key)" @saved="markMcpReadDraftSaved(card.key)" />
          </div>
          <div v-if="scriptDraftCards.length" class="flex flex-col gap-2" data-test="script-draft-cards">
            <ScriptDraftCard v-for="card in scriptDraftCards" :key="card.key" :card="card" @dismiss="dismissScriptDraft(card.key)" @added="markScriptDraftAdded(card.key, $event)" @placed="markScriptDraftPlaced(card.key)" @replaced="markScriptDraftReplaced(card.key, $event)" />
          </div>
          <div v-if="widgetDraftCards.length" class="flex flex-col gap-2" data-test="widget-draft-cards">
            <WidgetDraftCard v-for="card in widgetDraftCards" :key="card.key" :card="card" @dismiss="dismissWidgetDraft(card.key)" @added="markWidgetDraftAdded(card.key)" @changed="(build, change) => rebuildWidgetDraft(card.key, build, change)" @retried="(build) => retryWidgetDraft(card.key, build)" @back="undoWidgetDraftChange(card.key)" />
          </div>
        </template>
      </ChatMessages>

      <div v-if="draftCards.length" class="setup-cards chat-column flex flex-col gap-2 pb-2" data-test="draft-cards">
        <DraftCard v-for="card in draftCards" :key="card.key" :card="card" @dismiss="dismissDraft(card.key)" @saved="markDraftSaved(card.key)" />
      </div>

      <div v-if="panelDraftCards.length" class="setup-cards chat-column flex flex-col gap-2 pb-2" data-test="panel-draft-cards">
        <PanelDraftCard v-for="card in panelDraftCards" :key="card.key" :card="card" @dismiss="dismissPanelDraft(card.key)" @added="markPanelDraftAdded(card.key)" />
      </div>

      <div v-if="watchDraftCards.length" class="setup-cards chat-column flex flex-col gap-2 pb-2" data-test="watch-draft-cards">
        <WatchDraftCard v-for="card in watchDraftCards" :key="card.key" :card="card" @dismiss="dismissWatchDraft(card.key)" @started="markWatchDraftStarted(card.key)" />
      </div>

      <div v-if="boardDraftCards.length" class="setup-cards chat-column flex flex-col gap-2 pb-2" data-test="board-draft-cards">
        <BoardDraftCard v-for="card in boardDraftCards" :key="card.key" :card="card" @dismiss="dismissBoardDraft(card.key)" @added="markBoardDraftAdded(card.key)" />
      </div>

      <div v-if="sourceDraftCards.length" class="setup-cards chat-column flex flex-col gap-2 pb-2" data-test="source-draft-cards">
        <SourceDraftCard v-for="card in sourceDraftCards" :key="card.key" :card="card" @dismiss="dismissSourceDraft(card.key)" />
      </div>

      <div v-if="placesMapCards.length" class="setup-cards chat-column flex flex-col gap-2 pb-2" data-test="places-map-cards">
        <PlacesMapCard v-for="(card, i) in placesMapCards" :key="card.key" :card="card" :open="i === placesMapCards.length - 1" @dismiss="dismissPlacesMap(card.key)" />
      </div>

      <div v-if="setupCards.length" class="setup-cards chat-column flex flex-col gap-2 pb-2" data-test="setup-cards">
        <component
          :is="card.kind === 'folder' ? FolderSetupCard : SetupCard"
          v-for="card in setupCards"
          :key="card.key"
          :card="card"
          @dismiss="dismissSetup(card.key)"
          @retry="(text: string) => { inputMessage = text; dismissSetup(card.key); chatInputRef?.focus(); }"
        />
      </div>

      <p v-if="suggestedJob" class="composer-line" data-test="job-suggestion">
        <span>Building something? Starting with /{{ suggestedJob }} gives the assistant the building tools in full and leaves more room.</span>
        <button type="button" class="composer-line-action" data-test="job-suggestion-use" @click="useSuggestedJob">Use /{{ suggestedJob }}</button>
      </p>
      <p v-if="activeJob" class="composer-line" data-test="job-mode" role="status" title="The assistant sees the building tools in full.">
        <span class="font-medium text-primary">{{ JOB_LABELS[activeJob] ?? activeJob }} mode</span>
        <button type="button" class="composer-line-action" data-test="job-mode-exit" @click="activeJob = null">Exit</button>
      </p>
      <div class="composer-column chat-composer">
      <ChatInput
        ref="chatInputRef"
        :compact="isMobile"
        :can-review="!!currentSessionId"
        :drafting="automationDrafting"
        :goal-drafting="goalDrafting"
        :automate-blocked="currentSessionFailed ? AUTOMATE_FAILED_CHAT : ''"
        :loading="loading"
        :input-message="inputMessage"
        :queued="queuedText"
        :model-note="modelNote"
        :workspace-id="workspaceId"
        @send="handleSend"
        @unqueue="messageQueue.remove()"
        @cancel="cancel"
        @review="startReview()"
        @automate="startAutomation()"
        @goal="startGoal()"
        :settings-label="settingsLabel"
        @capabilities="openCapabilities"
        @settings="settingsOpen = true"
        @update:input-message="inputMessage = $event"
      >
        <template #tools>
          <RunSettings
            v-if="shownProfile && !isMobile"
            v-model:profile="profileChoice"
            v-model:model="model"
            v-model:helpers="helpersOn"
            v-model:scene="sceneOn"
            v-bind="runSettings"
            :model-name="pickedModel"
            align="right"
          />
        </template>
      </ChatInput>
      <!-- A phone's choices open from the + menu, as a sheet. -->
      <RunSettings
        v-if="shownProfile && isMobile"
        v-model:open="settingsOpen"
        v-model:profile="profileChoice"
        v-model:model="model"
        v-model:helpers="helpersOn"
        v-model:scene="sceneOn"
        v-bind="runSettings"
        bare
        sheet
      />
      </div>
      <HomeIdeas v-if="homeShown && !compact" class="chat-column" :panel="capabilityPanel" :compact="false" @open="openCapabilities" @use="useCapability" />
    </div>

    <CapabilitySheet @use="useCapability" :open="capabilitiesOpen" :panel="capabilityPanel" :loading="capabilityLoading" :error="capabilityError" :compact="isMobile" :workspace-id="workspaceId" @close="capabilitiesOpen = false" />

    <MemoryReviewDialog
      :open="reviewOpen"
      :loading="reviewLoading"
      :saving="reviewSaving"
      :error="reviewError"
      :items="reviewItems"
      :selected-count="reviewSelected"
      @update:open="(open: boolean) => { if (!open) closeReview(); }"
      @toggle="toggleReviewItem"
      @save="handleSaveReview"
      @retry="startReview()"
    />

    <!-- Teleported with the other overlays opened from here, so its scrim covers the whole screen. -->
    <Teleport to="body">
      <ConfirmDialog
        v-model="showModelBusy"
        :title="MODEL_BUSY_DIALOG_TITLE"
        :message="modelBusyMessage || MODEL_BUSY_DIALOG_MESSAGE"
        type="warning"
        :confirm-text="MODEL_BUSY_WAIT_LABEL"
        :cancel-text="MODEL_BUSY_CANCEL_LABEL"
        @confirm="dismissModelBusy"
        @cancel="handleModelBusyCancel"
      />
    </Teleport>
  </div>
</template>

<style scoped lang="postcss">
.assistant-shell {
  @apply h-full flex overflow-hidden relative;
}

/* ── Mobile drawer + backdrop ── */
.mobile-backdrop {
  @apply absolute inset-0 bg-scrim/50 z-30;
}

/* The list slides over the chat box (a phone's, or the ask panel's), never over the top strip or the tab bar. */
.mobile-drawer {
  @apply absolute left-0 top-0 bottom-0 w-[86%] max-w-[340px] z-40;
}

/* ── Drawer transitions ── */
.drawer-enter-active {
  transition: transform 250ms cubic-bezier(0.4, 0, 0.2, 1);
}
.drawer-leave-active {
  transition: transform 200ms cubic-bezier(0.4, 0, 0.2, 1);
}
.drawer-enter-from,
.drawer-leave-to {
  transform: translateX(-100%);
}
.drawer-enter-to,
.drawer-leave-from {
  transform: translateX(0);
}

/* ── Backdrop fade ── */
.fade-enter-active,
.fade-leave-active {
  transition: opacity 200ms ease;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}

/* ── Chat area ── */
.chat-area {
  /* One column for the conversation and its cards, centred. It takes the width of the page up to 80rem, so tables, code, drawings and
     cards have room; running text inside it stops at --chat-measure, where a line is still easy to follow.
     The message box, and the lines that belong to it, keep a narrower column in the same middle: one size in a new chat and in a long one. */
  --chat-width: 80rem;
  --chat-measure: 62rem;
  --chat-side: 1rem;
  --chat-gutter: max(var(--chat-side), calc((100% - var(--chat-width)) / 2));
  --composer-width: 46rem;
  --composer-gutter: max(var(--chat-side), calc((100% - var(--composer-width)) / 2));
  @apply flex-1 flex flex-col bg-canvas relative min-w-0;
}
.chat-column {
  padding-inline: var(--chat-gutter);
}
.composer-column {
  padding-inline: var(--composer-gutter);
}
/* A line about the box, above it: it starts and ends where the text in the box does (the box's border and two paddings), with room under it. */
.composer-line {
  @apply m-0 flex flex-none items-center gap-3 pb-2.5 pt-2 text-[length:var(--text-small)] text-secondary;
  padding-inline: calc(var(--composer-gutter) + 1rem + 1px);
}
.composer-line-action {
  @apply ml-auto flex-none border-0 bg-transparent p-0 text-muted underline underline-offset-2 hover:text-primary;
  cursor: pointer;
}
.chat-composer {
  @apply flex-none;
  padding-bottom: calc(0.75rem + env(safe-area-inset-bottom));
}

@media (min-width: 1024px) {
  .chat-area { --chat-side: 2.5rem; }
}
/* A new chat on a roomy screen: the heading, the message box and the examples sit together in the middle, in a narrow column. */
.chat-area.is-home { --chat-width: var(--composer-width); }
.chat-area.is-home { @apply justify-center gap-3 pb-[8vh]; }
.chat-area.is-home :deep(.message-container) { @apply flex-none overflow-visible py-0; }
.chat-area.is-home .chat-composer { @apply pb-1; }
/* The chat's own bar (a tablet) stays at the top, not in the middle with them. */
.chat-area.is-home > .chat-header { @apply absolute inset-x-0 top-0; }

.chat-header {
  @apply flex h-14 flex-none items-center justify-between gap-2 bg-canvas px-1.5 z-20;
}
/* In the app's header strip: the strip is the bar. */
.chat-header--strip {
  @apply h-full bg-transparent px-0;
}
.chat-title {
  @apply flex min-w-0 flex-1 flex-col items-center justify-center text-center leading-tight;
}
.chat-header--strip .chat-title {
  @apply flex-row justify-start gap-3 text-left;
}
.chat-status {
  @apply flex min-w-0 max-w-full items-center gap-1.5 text-[length:var(--text-small)] text-muted;
}

:deep(.new-chat), .new-chat {
  @apply w-full !justify-start gap-2.5 px-2.5 font-sans text-[length:var(--text-body)] !text-primary;
}
:deep(.new-chat--rail), .new-chat--rail {
  @apply !justify-center px-0;
}

.badge-dot {
  @apply absolute right-1.5 top-1.5 h-2 w-2 rounded-full bg-accent-brand;
}

.guardrail-banner-wrapper {
  @apply px-4 py-2;
}

.chat-processing-banner {
  @apply m-0 px-6 py-3 text-[length:var(--text-small)] text-muted;
}
</style>
