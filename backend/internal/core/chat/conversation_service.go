package chat

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/assistant/failures"
	"llm-proxy/internal/core/assistant/profile"
	"llm-proxy/internal/core/assistant/usage"
	"llm-proxy/internal/core/memorycapture"
	"llm-proxy/internal/core/nextsteps"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/run"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/models"
)

// ConversationDeps provides the external dependencies for ConversationService.
// Implemented by the HTTP handler layer.
type ConversationDeps interface {
	run.OptionDeps
	SelectModels() (string, string)
	// Profiles is the prompt-profile catalog a run's behaviour is resolved from.
	Profiles() *profile.Catalog
	// EffectiveToolCallFormat resolves the model's tool_call_format, probing
	// local endpoints for native tool support when unset (cached).
	EffectiveToolCallFormat(ctx context.Context, modelName string) string
	ProcessLogger(workspaceID string) logging.Logger
	Events() assistant.EventPublisher
	RunLoggingEnabled() bool
	// StepServices are the owner's MCP servers and HTTP sources that are ready, for the next steps after a chat used one (ADR-0100).
	StepServices(ctx context.Context) []models.StepService
}

// ConversationStore is what a conversation turn reads and writes: its session, the workspace config and the task
// file that holds the workspace's notes. *persistence.WorkspaceManager satisfies it.
type ConversationStore interface {
	ReadSession(workspaceID, sessionID string) (*models.AssistantSession, error)
	WriteSession(workspaceID string, session *models.AssistantSession) error
	ReadConfig(workspaceID string) (*models.WorkspaceConfig, error)
	assistant.TaskFileReader
}

var _ ConversationStore = (*persistence.WorkspaceManager)(nil)

type conversationService struct {
	deps        ConversationDeps
	persistence ConversationStore
	extractor   *memorycapture.Extractor
}

func NewConversationService(deps ConversationDeps, persistence ConversationStore) ConversationService {
	return &conversationService{deps: deps, persistence: persistence, extractor: memorycapture.NewExtractor(tools.ContainsSecret)}
}

func (s *conversationService) Execute(ctx context.Context, req ExecuteRequest) (ExecuteResult, error) {
	workspaceID, conversationID, message, timezone := req.WorkspaceID, req.ConversationID, req.Message, req.Timezone
	log, events := req.Log, req.Events
	if workspaceID == "" {
		workspaceID = defaultWorkspaceID
	}

	// 1. Resolve or create session
	session, err := s.resolveSession(workspaceID, conversationID, req.ContextVersion, timezone, log)
	if err != nil {
		return ExecuteResult{}, fmt.Errorf("resolve session: %w", err)
	}

	// The conversation's zone (fixed when it began, as its prompt shows) is what the
	// agent's tools read a local time in.
	chatZone := cmp.Or(session.Timezone, timezone)
	ctx = models.WithChatTimezone(ctx, chatZone)

	// 2. Model config
	modelName, useNativeTools := s.resolveModelConfig(ctx, workspaceID, conversationID, message)

	// 3. Build or update history under the run's prompt profile
	runProfile := s.resolveProfile(ctx, workspaceID, session, req.Agent)
	s.initSession(session, workspaceID, turnMessage{text: message, held: req.Held}, conversationSystemMessage(s.persistence, session, chatZone, runProfile, useNativeTools), log)

	// The turn's run record rides on its user message: set now so mid-run
	// checkpoints carry the model and start, finished when the agent returns.
	run := startTurnRun(session.History, modelName)
	s.captureMemories(ctx, run, workspaceID, session.ID, message, runProfile, log)

	// 4. Run setup
	execCtx, clean := s.setupRun(ctx, session.ID, workspaceID, events)
	defer clean()

	// Publish session_started AFTER setupRun clears the recent buffer so the
	// event is retained in `recent` for replay. A refreshed / reopened tab
	// reconstructs the running turn from the replay, anchored by this
	// session_started and the user-message snippet it carries — without it the
	// frontend has no user anchor and cannot render the reconstructed turn.
	PublishSessionLifecycle(events, workspaceID, session.ID, message, assistant.PhaseSessionStarted)

	// Snapshot the session after the user message is appended — used as the
	// base for mid-execution checkpoint rebuilding.
	baseHistory := make([]proxy.Message, len(session.History))
	copy(baseHistory, session.History)

	// 5. Build agent options
	observer, collected := s.buildObserver(baseHistory, session, workspaceID, events, req.Recorder, log)

	agent := assistant.NewAgent(req.Client, req.Provider, req.Engine, s.agentOptions(chatAgentRun{
		modelName: modelName, workspaceID: workspaceID, sessionID: session.ID, log: log,
		observer: observer, excludeTools: req.ExcludeTools, profile: runProfile, memory: session.Memory,
	}))

	// 6. Execute agent
	llmHistory := withLocalTime(FilterCancelledTurns(session.History, session.CancelledIndices), time.Now(), chatZone)
	if s.helpersAsked(ctx, runProfile) {
		llmHistory = withHelpersNote(llmHistory)
	}
	sceneOn := models.SceneRequested(ctx)
	hinted := toolHintFor(log, req.ToolHint, func(name string) bool { return agent.Offers(execCtx, name) })
	agent.KeepSchemaWhole(hinted)
	agent.SetJob(jobFor(req.Job, hinted), message)
	llmHistory = withToolHintNote(llmHistory, hinted)
	llmHistory = withSceneNote(llmHistory, sceneOn)
	llmHistory = withAnimationNote(llmHistory, sceneOn)
	reply, updatedHistory, agErr := agent.Execute(execCtx, llmHistory)
	// The memory the run showed rides on the session, so the next turn's head is the same bytes (pitfall 92).
	if snap := agent.MemorySnapshot(); snap != nil {
		session.Memory = snap
	}
	finishTurnRun(run, usage.FromContext(execCtx), agent.ToolWarnings())

	// 8. Handle result
	if agErr != nil {
		if errors.Is(agErr, context.Canceled) {
			return s.handleCancelResult(session, workspaceID, reply, updatedHistory, llmHistory, events, collected(), log, agErr), nil
		}
		log.Error("assistant execution failed", "error", agErr)
		return s.handleErrorResult(session, workspaceID, reply, updatedHistory, llmHistory, events, log, agErr)
	}

	// 9. Persist final history, then offer the owner next steps while the turn still holds its claim
	result := s.handleSuccessResult(session, workspaceID, reply, updatedHistory, llmHistory, events, log)
	stepsRun := agent.StepsRun(execCtx, s.deps.StepServices)
	stepsRun.Past = nextsteps.PastReads(llmHistory) // a read made again is offered as a routine (ADR-0110)
	s.offerNextSteps(execCtx, req, nextStepsCall{sessionID: session.ID, model: modelName, run: stepsRun})
	return result, nil
}

// Bounds of the next-steps call (ADR-0095): a short answer (thinking off on a local model), and a time limit so it never holds a turn
// for long.
const (
	nextStepsTimeout     = 20 * time.Second
	nextStepsMaxTokens   = 2048 // room for a cloud model that still reasons; a short answer costs nothing extra
	nextStepsTemperature = 0.2
	nextStepsEventPrefix = "sse_steps_"
)

// nextStepsCall is what one turn's next steps are asked from.
type nextStepsCall struct {
	sessionID, model string
	run              nextsteps.Run
}

// offerNextSteps asks the turn's model which next steps fit and sends the checked steps to the chat. It runs only when a capability tool
// ran in an attended web chat (Agent.StepsRun) and an action fits, after the answer is saved and published, inside the turn, so Stop or
// the next message cancels it. The chat is told first that steps are coming, and then always gets the steps or none, so its wait ends
// on a failure, a cancel or a timeout too. A failure is logged without the prompt; an answer is logged as the actions shown, the count of
// picks, the action id of each kept step, and each dropped pick's reason with its action id when it was one shown, never text or a value
// the model wrote.
func (s *conversationService) offerNextSteps(ctx context.Context, req ExecuteRequest, call nextStepsCall) {
	in := nextsteps.Input{Message: req.Message, Run: call.run}
	if req.Client == nil || req.Events == nil || !nextsteps.Offerable(in) {
		return
	}
	if req.Answered != nil {
		req.Answered()
	}
	workspaceID := cmp.Or(req.WorkspaceID, defaultWorkspaceID)
	publish := func(p assistant.NextStepsPayload) {
		p.WorkspaceID = workspaceID
		req.Events.Publish(workspaceID, assistant.AgentEvent{
			ID:             fmt.Sprintf("%s%t_%d", nextStepsEventPrefix, p.Pending, time.Now().UnixNano()),
			Type:           assistant.EventNextSteps,
			Channel:        assistant.ChannelAssistant,
			ConversationID: call.sessionID,
			Payload:        p,
			Timestamp:      time.Now(),
		})
	}
	publish(assistant.NextStepsPayload{Pending: true})
	ctx, cancel := context.WithTimeout(ctx, nextStepsTimeout)
	defer cancel()
	model := Completer{Client: req.Client, Model: call.model, MaxTokens: nextStepsMaxTokens, Temperature: nextStepsTemperature}
	picked, err := nextsteps.Pick(ctx, model, in)
	switch {
	case req.Log == nil:
	case err != nil && !errors.Is(err, context.Canceled):
		req.Log.Warn("next steps were not offered", "error", err, "session", call.sessionID)
	case err == nil:
		req.Log.Info("next steps picked", "session", call.sessionID, "model", call.model, "shown", picked.Shown,
			"picks", picked.Picks, "kept", picked.Kept, "dropped", picked.DropLines())
	}
	publish(assistant.NextStepsPayload{Steps: picked.Steps})
}

// startTurnRun attaches a run record to the turn's user message — the last
// message after initSession — and returns it (nil when there is none). Queue
// wait is not counted: the run lane admits the chat before Execute.
func startTurnRun(history []proxy.Message, modelName string) *models.TurnRun {
	if len(history) == 0 || history[len(history)-1].Role != proxy.UserRole {
		return nil
	}
	run := &models.TurnRun{Model: modelName, StartedAt: time.Now()}
	history[len(history)-1].Run = run
	return run
}

// finishTurnRun stamps how long the turn ran, the tokens the provider
// reported and the run's tool warnings; a nil record is a no-op.
func finishTurnRun(run *models.TurnRun, tracker *usage.Tracker, warnings []string) {
	if run == nil {
		return
	}
	run.DurationMs = time.Since(run.StartedAt).Milliseconds()
	run.Warnings = warnings
	if tracker != nil {
		run.Subagents = tracker.Subagents()
		run.ContextOverflows = tracker.ContextOverflows()
		run.PromptTokens, run.CompletionTokens = tracker.ReportedUsage()
		run.CachedTokens = tracker.ReportedCached()
		run.FirstByteMs = tracker.FirstByte().Milliseconds()
	}
}

// NormalizeConversationID returns the given conversation ID, or generates a
// fresh "conv_<timestamp>" ID when it is empty. It is the single source of
// truth for new-conversation ID generation, used both when resolving a session
// and when creating the per-run recording directory so the two agree on the
// same ID for a brand-new conversation.
func NormalizeConversationID(conversationID string) string {
	if conversationID == "" {
		return "conv_" + time.Now().Format("20060102150405")
	}
	return conversationID
}

func (s *conversationService) resolveSession(workspaceID, conversationID, contextVersion, timezone string, log logging.Logger) (*models.AssistantSession, error) {
	session, sErr := s.persistence.ReadSession(workspaceID, conversationID)
	if sErr != nil {
		log.Error("failed to load session", "error", sErr)
		return nil, fmt.Errorf("persistence error: %w", sErr)
	}

	if session == nil {
		conversationID = NormalizeConversationID(conversationID)
		session = &models.AssistantSession{
			ID:             conversationID,
			WorkspaceID:    workspaceID,
			ContextVersion: contextVersion,
			Timezone:       timezone,
			History:        []proxy.Message{},
		}
	}
	return session, nil
}

func (s *conversationService) resolveModelConfig(ctx context.Context, workspaceID, conversationID, message string) (modelName string, useNativeTools bool) {
	procLog := s.deps.ProcessLogger(workspaceID)
	procLog.Info("Assistant request started", "conversation", conversationID, "message", message)

	// The operator may pick the model for this one message; otherwise the primary.
	if modelName = models.GetModelOverride(ctx); modelName == "" {
		modelName, _ = s.deps.SelectModels()
	}
	// Effective format (explicit override / cloud native default / cached
	// local capability probe) — the same resolution automations use.
	useNativeTools = s.deps.EffectiveToolCallFormat(ctx, modelName) == "native"
	return
}

// resolveProfile picks the run's prompt profile: the one this message asked for (which the conversation then keeps),
// else the conversation's, else the workspace's, else the default for chats.
func (s *conversationService) resolveProfile(ctx context.Context, workspaceID string, session *models.AssistantSession, agent string) profile.Profile {
	if requested := models.GetProfileRequest(ctx); requested != "" {
		session.Profile = requested
	}
	var workspaceDefault string
	if cfg, err := s.persistence.ReadConfig(workspaceID); err == nil {
		workspaceDefault = cfg.AssistantProfile
	}
	// A one-message agent outranks the conversation's profile for this turn only; it is never stored.
	return s.deps.Profiles().Resolve(profile.KindAssistant, agent, session.Profile, workspaceDefault)
}

// turnMessage is the turn's user message; held means Hold already saved it as the session's last message.
type turnMessage struct {
	text string
	held bool
}

// initSession puts the turn's user message into the session (unless Hold already did), under the current system
// message, and saves it.
func (s *conversationService) initSession(session *models.AssistantSession, workspaceID string, msg turnMessage, system string, log logging.Logger) {
	if !msg.held || !endsWithUserMessage(session.History, msg.text) {
		session.History = append(session.History, proxy.Message{Role: proxy.UserRole, Content: msg.text})
	}
	session.History = withSystemMessage(session.History, system)
	// Only the stored file's last-resort ceiling: the model's prompt is bounded by the sieve (context_budget), so a
	// smaller cap here would drop the conversation itself (it once kept only the first question and the newest turn).
	session.History = TruncateHistory(session.History, MaxPersistedHistoryChars)

	// Persist early so the session appears in the conversation sidebar
	if pErr := s.persistence.WriteSession(workspaceID, session); pErr != nil {
		log.Warn("failed to persist session on user message", "error", pErr)
	}
}

// defaultWorkspaceID is the workspace a turn that names none runs in.
const defaultWorkspaceID = "default"

// endsWithUserMessage reports whether history's last message is the user message text.
func endsWithUserMessage(history []proxy.Message, text string) bool {
	n := len(history)
	return n > 0 && history[n-1].Role == proxy.UserRole && history[n-1].Content == text
}

// Hold saves the turn's message before the turn waits for the run lane or its model (Execute adds the system message
// when it runs), so the conversation is listed while it waits and a Stop during the wait leaves it on disk.
func (s *conversationService) Hold(req ExecuteRequest) error {
	workspaceID := cmp.Or(req.WorkspaceID, defaultWorkspaceID)
	session, err := s.resolveSession(workspaceID, req.ConversationID, req.ContextVersion, req.Timezone, req.Log)
	if err != nil {
		return fmt.Errorf("hold the message: %w", err)
	}
	if endsWithUserMessage(session.History, req.Message) {
		// A resend of a message no reply followed (a failed or stopped turn) is that same message, not a new one.
		// A Stop marked it cancelled; it is about to run again.
		last := len(session.History) - 1
		session.CancelledIndices = slices.DeleteFunc(session.CancelledIndices, func(i int) bool { return i == last })
	} else {
		session.History = append(session.History, proxy.Message{Role: proxy.UserRole, Content: req.Message})
	}
	if err := s.persistence.WriteSession(workspaceID, session); err != nil {
		return fmt.Errorf("hold the message: %w", err)
	}
	return nil
}

// Drop ends a held turn that never reached Execute. A cancel (a Stop, or the run lane refusing the turn) marks the
// message stopped, as a Stop mid-run does; any other cause is saved under it as the turn's error, so a reload shows why
// it never ran. The run's end is published either way so the chat stops showing it as running.
func (s *conversationService) Drop(req ExecuteRequest, cause error) {
	workspaceID := cmp.Or(req.WorkspaceID, defaultWorkspaceID)
	session, err := s.persistence.ReadSession(workspaceID, req.ConversationID)
	if err != nil || session == nil || !endsWithUserMessage(session.History, req.Message) {
		return
	}
	if errors.Is(cause, context.Canceled) {
		session.CancelledIndices = append(session.CancelledIndices, len(session.History)-1)
	} else {
		session.History = append(session.History, proxy.Message{Role: proxy.AssistantRole, Error: cause.Error()})
	}
	if err := s.persistence.WriteSession(workspaceID, session); err != nil && req.Log != nil {
		req.Log.Warn("failed to save a turn that never ran", "error", err, "session", session.ID)
	}
	if req.Events != nil {
		endAssistantRun(req.Events, workspaceID, session.ID)
	}
}

func (s *conversationService) setupRun(ctx context.Context, sessionID, workspaceID string, events assistant.EventPublisher) (execCtx context.Context, clean func()) {
	// Reuse a run ID already threaded into the context (the HTTP handler sets
	// it so the recorder's SetDirForRun/CloseRun keys match the agent's
	// recording file). A mismatched ID orphaned the recording file + fd + sync
	// goroutine forever (the recorder's CloseRun could never find the state
	// written under the service-generated ID).
	runID := models.GetRunID(ctx)
	if runID == "" {
		runID = models.NewRunID()
	}
	execCtx = models.WithTaskName(ctx, sessionID)
	execCtx = models.WithRunID(execCtx, runID)
	execCtx = usage.WithTracker(execCtx)

	events.Clear(workspaceID, assistant.ChannelAssistant)
	// Clear stale events from previous runs so new SSE connection doesn't replay old events
	clean = func() { events.Clear(workspaceID, assistant.ChannelAssistant) }
	return
}

// keepToolCard keeps a card a tool offered on the session, once, and only the newest models.MaxSessionCards: the live event reaches only a browser
// whose stream is open at that moment, and the session is what every later reader has.
func keepToolCard(session *models.AssistantSession, ev assistant.AgentEvent) {
	if ev.Type != assistant.EventToolCard {
		return
	}
	p, ok := ev.Payload.(assistant.ToolCardPayload)
	if !ok || p.Kind == "" {
		return
	}
	for _, c := range session.Cards {
		if c.Kind == p.Kind && string(c.Data) == string(p.Data) {
			return
		}
	}
	session.Cards = append(session.Cards, models.SessionCard{Kind: p.Kind, Data: p.Data, WorkspaceID: p.WorkspaceID})
	if over := len(session.Cards) - models.MaxSessionCards; over > 0 {
		session.Cards = append([]models.SessionCard(nil), session.Cards[over:]...)
	}
}

func (s *conversationService) buildObserver(baseHistory []proxy.Message, session *models.AssistantSession, workspaceID string, events assistant.EventPublisher, recorder assistant.EventRecorder, log logging.Logger) (assistant.Observer, func() []assistant.AgentEvent) {
	var collectedEvents []assistant.AgentEvent
	sessionStep := 0

	obs := func(ev assistant.AgentEvent) {
		// Keep the newest snapshot of a stream only: reasoning and tool_stream
		// carry the text so far, and buildPartialHistory rescans this log on every
		// tool result, so keeping each one cost ~11 MB and a quadratic rescan on
		// a four-minute run.
		if n := len(collectedEvents); n > 0 && assistant.SupersedesSnapshot(collectedEvents[n-1], ev) {
			collectedEvents = collectedEvents[:n-1]
		}
		collectedEvents = append(collectedEvents, ev)
		keepToolCard(session, ev)
		events.Publish(workspaceID, ev)
		if recorder != nil {
			if recErr := recorder.Write(ev); recErr != nil {
				log.Warn("failed to write event to recording", "error", recErr)
			}
		}
		// Checkpoint the session on every completed tool cycle / final message so
		// a page refresh (or a click on the running session from the sidebar)
		// returns the latest committed tool calls and results — the documented
		// contract (session-source-backend-driven.md) is unconditional, no
		// throttling. The copy is shallow: the original session.History is never
		// mutated mid-run, so the final success/cancel paths append cleanly.
		if ev.Type == assistant.EventToolResult || ev.Type == assistant.EventMessage {
			cp := *session
			cp.History = buildPartialHistory(baseHistory, collectedEvents)
			if err := s.persistence.WriteSession(workspaceID, &cp); err != nil {
				log.Warn("checkpoint persist failed", "error", err, "session", session.ID)
			}
		}
		if ev.Type == assistant.EventToolCall {
			sessionStep++
			PublishSessionLifecycle(events, workspaceID, session.ID, fmt.Sprintf("Step %d: %s", sessionStep, ev.Payload), assistant.PhaseSessionProgress)
		}
	}

	return obs, func() []assistant.AgentEvent { return collectedEvents }
}

// chatAgentRun is what one chat turn's agent is built from.
type chatAgentRun struct {
	modelName, workspaceID, sessionID string
	log                               logging.Logger
	observer                          assistant.Observer
	excludeTools                      []string
	profile                           profile.Profile
	memory                            *models.MemorySnapshot // the conversation's memory snapshot, nil on its first run
}

// agentOptions resolves the options a chat turn's agent runs with; the workspace's memory setting is the turn's own
// choice, above the profile's.
func (s *conversationService) agentOptions(r chatAgentRun) assistant.AgentOptions {
	opts := run.ResolveOptions(s.deps, run.Spec{
		Kind: profile.KindAssistant, WorkspaceID: r.workspaceID, ConversationID: r.sessionID, Model: r.modelName,
		Profile: r.profile, Logger: r.log, Observer: r.observer,
		Overrides: run.Overrides{ExcludedTools: r.excludeTools, Memory: s.workspaceMemory(r.workspaceID)},
	})
	opts.MemorySnapshot = r.memory
	return opts
}

// workspaceMemory is the workspace's hot-memory setting for its chats (inherit when it has none).
func (s *conversationService) workspaceMemory(workspaceID string) models.MemoryMode {
	if cfg, err := s.persistence.ReadConfig(workspaceID); err == nil {
		return cfg.AssistantMemory
	}
	return models.MemoryModeInherit
}

func (s *conversationService) handleCancelResult(session *models.AssistantSession, workspaceID, reply string, updatedHistory, llmHistory []proxy.Message, events assistant.EventPublisher, collected []assistant.AgentEvent, log logging.Logger, cancelErr error) ExecuteResult {
	log.Info("assistant execution canceled by user", "error", cancelErr)

	if len(updatedHistory) >= len(llmHistory) {
		cancelNewMessages := updatedHistory[len(llmHistory):]
		session.History = append(session.History, cancelNewMessages...)
	} else {
		log.Warn("updatedHistory shorter than llmHistory (cancel)", "updated", len(updatedHistory), "llm", len(llmHistory))
	}

	// Preserve the failure that prompted the cancel (e.g. upstream connection
	// errors) so a reloaded session shows why the run stopped instead of a bare
	// "Response interrupted" marker. Mirrors handleErrorResult's error marker;
	// best-effort no-op when the run saw no failures.
	if errText := lastRunFailureText(collected); errText != "" {
		session.History = append(session.History, proxy.Message{
			Role:    proxy.AssistantRole,
			Error:   errText,
			Content: "",
		})
	}

	_, canceledUserIdx := ComputeCancelIndices(session.History)
	if canceledUserIdx >= 0 {
		session.CancelledIndices = append(session.CancelledIndices, canceledUserIdx)
	}

	if pErr := s.persistence.WriteSession(workspaceID, session); pErr != nil {
		log.Error("failed to save session after cancel", "error", pErr)
	}
	endAssistantRun(events, workspaceID, session.ID)

	return ExecuteResult{
		Reply:          reply,
		ConversationID: session.ID,
		WorkspaceID:    session.WorkspaceID,
		Canceled:       true,
	}
}

// lastRunFailureText returns the most recent failure text from the collected
// run events, or "" when the run saw no failures. It checks terminal error
// events first, then upstream transport/status retry notices (which carry the
// provider error text). Used by the cancel path to preserve why the run was
// interrupted so a reloaded session renders the error instead of a bare
// "Response interrupted" banner.
func lastRunFailureText(collected []assistant.AgentEvent) string {
	for i := len(collected) - 1; i >= 0; i-- {
		ev := collected[i]
		switch ev.Type {
		case assistant.EventError:
			if m, ok := ev.Payload.(map[string]string); ok && m["error"] != "" {
				return m["error"]
			}
		case assistant.EventUpstream:
			if p, ok := ev.Payload.(assistant.UpstreamEventPayload); ok && p.Error != "" {
				return p.Error
			}
		}
	}
	return ""
}

func (s *conversationService) handleSuccessResult(session *models.AssistantSession, workspaceID, reply string, updatedHistory, llmHistory []proxy.Message, events assistant.EventPublisher, log logging.Logger) ExecuteResult {
	if len(updatedHistory) >= len(llmHistory) {
		newMessages := updatedHistory[len(llmHistory):]
		session.History = append(session.History, newMessages...)
	} else {
		log.Warn("updatedHistory shorter than llmHistory", "updated", len(updatedHistory), "llm", len(llmHistory))
	}
	session.History = TruncateHistory(session.History, MaxPersistedHistoryChars)

	if pErr := s.persistence.WriteSession(workspaceID, session); pErr != nil {
		log.Error("failed to save session", "error", pErr)
	}
	endAssistantRun(events, workspaceID, session.ID)

	return ExecuteResult{
		Reply:          reply,
		ConversationID: session.ID,
		WorkspaceID:    session.WorkspaceID,
	}
}

// handleErrorResult persists a terminal (non-cancel) run failure and surfaces it
// to the UI. Unlike the success path, `updatedHistory` may be empty or partial
// (an upstream failure can occur before any assistant output), so an explicit
// assistant-role error message is appended to guarantee the failure survives a
// reload instead of leaving a session that shows only the user prompt. The
// error event + session_completed lifecycle are still published so a live
// client sees the failure and the sidebar stops marking the session running.
func (s *conversationService) handleErrorResult(session *models.AssistantSession, workspaceID, reply string, updatedHistory, llmHistory []proxy.Message, events assistant.EventPublisher, log logging.Logger, runErr error) (ExecuteResult, error) {
	// Persist any partial assistant output the agent produced before failing.
	if len(updatedHistory) >= len(llmHistory) {
		newMessages := updatedHistory[len(llmHistory):]
		session.History = append(session.History, newMessages...)
	} else {
		log.Warn("updatedHistory shorter than llmHistory (error)", "updated", len(updatedHistory), "llm", len(llmHistory))
	}
	// Always append an explicit error marker so the failure is visible after a
	// reload even when the run produced no assistant output at all. The text is
	// the classified summary + hint — a raw upstream error body would be an
	// opaque JSON dump in the chat (the full error is in the logs).
	fi := failures.ClassifyRunFailure(runErr)
	errText := fi.Error
	if fi.Hint != "" {
		errText = fi.Error + "\n\n" + fi.Hint
	}
	session.History = append(session.History, proxy.Message{
		Role:    proxy.AssistantRole,
		Error:   errText,
		Content: "",
	})
	session.History = TruncateHistory(session.History, MaxPersistedHistoryChars)
	if pErr := s.persistence.WriteSession(workspaceID, session); pErr != nil {
		log.Error("failed to save session after error", "error", pErr)
	}

	// Surface the terminal mid-run failure to the UI: publish an error event
	// (the frontend renders an error segment and clears loading) and a
	// session_completed lifecycle so the sidebar stops showing the session as
	// running. Previously this failure only reached the logs, leaving the
	// bubble stuck on "thinking". The payload carries the classified summary +
	// optional hint (bounded, human-actionable) instead of the raw error.
	payload := map[string]string{"error": fi.Error}
	if fi.Hint != "" {
		payload["hint"] = fi.Hint
	}
	events.Publish(workspaceID, assistant.AgentEvent{
		ID:             fmt.Sprintf("sse_err_%d", time.Now().UnixNano()),
		Type:           assistant.EventError,
		Channel:        assistant.ChannelAssistant,
		ConversationID: session.ID,
		Payload:        payload,
		Timestamp:      time.Now(),
	})
	endAssistantRun(events, workspaceID, session.ID)

	return ExecuteResult{
		ConversationID: session.ID,
		WorkspaceID:    session.WorkspaceID,
	}, fmt.Errorf("assistant execution failed: %w", runErr)
}

// endAssistantRun seals a finished assistant run: it publishes the completed
// lifecycle (so the sidebar stops marking the session running) AND clears the
// channel's recent-event buffer. `recent` only needs to survive mid-run
// refreshes (a reloading client rebuilds the live turn from it); once the run
// is finished its history lives on disk. Clearing at the end — instead of only
// at the next run's setupRun — stops a finished run's events (stale "model is
// starting" notices, assistant messages) from replaying into a fresh/empty
// conversation view after a reconnect or new send.
func endAssistantRun(events assistant.EventPublisher, workspaceID, sessionID string) {
	PublishSessionLifecycle(events, workspaceID, sessionID, "", assistant.PhaseSessionCompleted)
	events.Clear(workspaceID, assistant.ChannelAssistant)
}

// helpersAsked reports whether this message asked for helpers and the run can use them: its profile names helpers and
// the sub-runner is set up. Otherwise the request is ignored, never an error.
func (s *conversationService) helpersAsked(ctx context.Context, p profile.Profile) bool {
	if !models.HelpersRequested(ctx) || len(p.Delegates) == 0 {
		return false
	}
	runner := s.deps.SubRunner()
	return runner != nil && runner.Enabled()
}
