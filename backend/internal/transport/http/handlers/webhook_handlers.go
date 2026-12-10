package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/chat"
	"llm-proxy/internal/core/commands"
	"llm-proxy/internal/core/eventbus"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/ratelimiter"
	"llm-proxy/internal/platform/safe"
	"llm-proxy/models"
	"net/http"
	"strings"
	"time"
)

// webhookRateLimitInterval bounds inbound messages per connector so an
// unauthenticated webhook cannot be used as a resource-exhaustion amplifier.
const webhookRateLimitInterval = time.Second

// AgentTurns runs one chat message as a turn: the part of the chat service a connector uses.
type AgentTurns interface {
	Run(ctx context.Context, req *chat.Request, log logging.Logger) (chat.ExecuteResult, error)
}

// WebhookHandler receives inbound messages from external platforms (Telegram,
// Slack, etc.) via POST /api/v1/webhooks/{connector_name} and routes them to
// either the slash commands (/remind, /research, /run, ...) or the agent.
// Replies are sent back through the same connector type.
type WebhookHandler struct {
	Registry func() models.RegistryData
	// Persistence reads the automation's last run; *persistence.WorkspaceManager satisfies it.
	Persistence interface {
		ReadState(workspaceID string) (*models.AgentState, error)
	}
	Events    assistant.EventPublisher
	CommTools *tools.CommunicationTools
	// AutomationEvents is the dispatcher's event bus: /run follows the automation it started there. nil: a started
	// automation is not followed.
	AutomationEvents *eventbus.Bus
	Turns            AgentTurns
	Logger           logging.Logger
	Limiter          ratelimiter.Limiter
	// OwnerTimezone returns the owner's configured IANA zone, or "" when unset.
	OwnerTimezone func() string
	// Commands are the slash commands (/remind, ...) answered without the assistant.
	Commands *commands.Registry
	// LockedDown, when it reports true, drops every inbound message after its secret is checked (lock down).
	LockedDown func() bool
	// Root returns the application's lifecycle context. A connector's turn, command and automation follow-up derive
	// from it, so shutdown (or a Restart) ends them. nil: context.Background (tests).
	Root func() context.Context
}

// replySendTimeout bounds one reply to a connector: a platform that never answers cannot hold the goroutine.
const replySendTimeout = 30 * time.Second

// base is the context a connector-originated piece of work derives from: the app's lifecycle context.
func (h *WebhookHandler) base() context.Context {
	if h.Root != nil {
		if ctx := h.Root(); ctx != nil {
			return ctx
		}
	}
	return context.Background()
}

// agentTimezone is the zone a connector-originated run reports to the agent: the
// owner's configured zone when it is set and valid, else UTC (a connector message
// carries no browser zone).
func (h *WebhookHandler) agentTimezone() string {
	owner := ""
	if h.OwnerTimezone != nil {
		owner = h.OwnerTimezone()
	}
	return models.ChatZone(owner, "")
}

// acceptedConnector finds the enabled connector a request is for and lets it through only when it is within the rate limit
// and carries the connector's secret. It has answered the request when it reports false.
func (h *WebhookHandler) acceptedConnector(w http.ResponseWriter, r *http.Request) (string, models.ConnectorConfig, bool) {
	vals, ok := requirePathParams(w, r, "connector_name")
	if !ok {
		return "", models.ConnectorConfig{}, false
	}
	connectorName := vals[0]

	cfg, ok := h.Registry().Communication.Connectors[connectorName]
	if !ok || !cfg.Enabled {
		h.Logger.Warn("webhook: connector not found or disabled", "connector", connectorName)
		writeJSONError(w, http.StatusNotFound, "connector not found or disabled")
		return "", cfg, false
	}

	// Per-connector rate limit: the webhook endpoint is public, so without a
	// bound a flood of messages would spawn unbounded agent runs.
	if h.Limiter != nil && !h.Limiter.Allow(connectorName, webhookRateLimitInterval) {
		h.Logger.Warn("webhook: rate limited", "connector", connectorName)
		writeJSONError(w, http.StatusTooManyRequests, "rate limited")
		return "", cfg, false
	}
	h.Logger.Info("webhook received", "connector", connectorName, "type", cfg.Type)

	if !h.authorized(r, connectorName, cfg) {
		writeJSONError(w, http.StatusUnauthorized, "invalid webhook token")
		return "", cfg, false
	}
	return connectorName, cfg, true
}

func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	connectorName, cfg, ok := h.acceptedConnector(w, r)
	if !ok {
		return
	}
	if h.droppedWhileLockedDown(w, connectorName) {
		return
	}

	message, chatID, err := parseInboundMessage(cfg.Type, r)
	if err != nil {
		h.Logger.Warn("webhook: parse failed", "connector", connectorName, "type", cfg.Type, "error", err)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !h.fromOwnerChat(connectorName, cfg, chatID) {
		respondJSON(w, map[string]string{"status": "ignored"})
		return
	}
	if message == "" {
		h.Logger.Info("webhook: empty message (non-text update ignored)", "connector", connectorName)
		respondJSON(w, map[string]string{"status": "ok"})
		return
	}

	workspaceID := cfg.Settings["workspace_id"]
	if workspaceID == "" {
		h.Logger.Warn("webhook: missing workspace_id in connector settings", "connector", connectorName)
		writeJSONError(w, http.StatusBadRequest, "connector has no workspace_id configured")
		return
	}
	h.Logger.Info("webhook: routing message", "connector", connectorName, "workspace", workspaceID, "chat_id", chatID)

	// Route: slash commands are answered in code (a turn command starts its turn,
	// /run its automation), everything else goes to the agent.
	in := inbound{workspaceID: workspaceID, connectorName: connectorName, connectorType: cfg.Type, chatID: chatID}
	if !h.handleCommand(in, message) {
		h.handleAgentMessage(in, message)
	}

	h.Logger.Info("webhook: processed successfully", "connector", connectorName)
	respondJSON(w, map[string]string{"status": "ok"})
}

// droppedWhileLockedDown answers a message that arrives during lock down and reports whether it did. The message is dropped but
// answered with a success, so the platform does not keep retrying it.
func (h *WebhookHandler) droppedWhileLockedDown(w http.ResponseWriter, connectorName string) bool {
	if h.LockedDown == nil || !h.LockedDown() {
		return false
	}
	h.Logger.Warn("webhook: message dropped, lock down is on", "connector", connectorName)
	respondJSON(w, map[string]string{"status": "locked_down"})
	return true
}

// authorized reports whether the request carries the connector's webhook secret. The endpoint is public, so a connector
// with no secret accepts nothing: with none set, anyone who found the URL could start agent runs. The log names the
// connector so the operator can find the one that needs a secret.
func (h *WebhookHandler) authorized(r *http.Request, connectorName string, cfg models.ConnectorConfig) bool {
	expected := cfg.Settings[models.ConnectorSettingWebhookToken]
	if expected == "" {
		h.Logger.Warn("webhook: refused, the connector has no webhook secret; open its settings and register the webhook", "connector", connectorName)
		return false
	}
	actual := r.Header.Get("X-Webhook-Token")
	if actual == "" {
		actual = r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	}
	// Constant-time compare so the token cannot be recovered via timing.
	if subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
		h.Logger.Warn("webhook: invalid webhook token", "connector", connectorName)
		return false
	}
	return true
}

// fromOwnerChat reports whether a message came from the chat the connector is set up for (its `chat_id` setting). The
// secret only proves a request came from the platform: anyone who finds the bot can message it, and a message that
// reached the agent would run with the workspace's tools. A connector with no chat_id accepts nobody (it cannot send
// anywhere either). Nothing is sent back to a stranger: a connector sends to its own chat, so a reply would go to the
// owner. The sender's chat ID is logged so a mistyped chat_id can be found; the per-connector rate limit bounds the log.
func (h *WebhookHandler) fromOwnerChat(connectorName string, cfg models.ConnectorConfig, chatID string) bool {
	want := cfg.Settings["chat_id"]
	if want != "" && chatID == want {
		return true
	}
	if chatID == "0" {
		// An update with no message (a button press, a member change) parses as chat 0: nobody to name in the log.
		return false
	}
	h.Logger.Warn("webhook: message from a chat that is not the connector's chat_id was dropped; if this is your own chat, set the connector's Chat ID to it",
		"connector", connectorName, "from_chat_id", chatID, "chat_id_configured", want != "")
	return false
}

// inbound is where a connector message came from: the workspace its connector serves, the connector, and the chat.
type inbound struct {
	workspaceID, connectorName, connectorType, chatID string
}

// handleCommand answers a registered slash command in the chat it came from and
// reports whether the message was one. A turn command's turn then runs the way
// any message does, its answer sent back to the chat.
func (h *WebhookHandler) handleCommand(in inbound, message string) bool {
	reply, handled := h.Commands.Execute(h.agentRunContext(in.connectorType), message, commands.Env{Zone: h.agentTimezone(), WorkspaceID: in.workspaceID})
	if !handled {
		return false
	}
	if reply.Text != "" {
		h.replyPlainToChat(in.connectorName, reply.Text)
	}
	if reply.Turn != nil && !reply.Failed {
		h.startAgentTurn(in, *reply.Turn)
	}
	if reply.Automation != "" && !reply.Failed && h.AutomationEvents != nil {
		h.followAutomation(in, reply.Automation)
	}
	return true
}

// followAutomation sends the result of an automation a command started (/run) to the chat when its run ends, or a
// pointer to Pulse when it is still running after 30 seconds.
func (h *WebhookHandler) followAutomation(in inbound, name string) {
	resultCh := make(chan string, 1)
	// Only this automation's own run: another automation finishing in the workspace
	// must not be taken for it.
	stream := assistant.AutomationStream(name)
	sub, _ := h.AutomationEvents.Subscribe(in.workspaceID, stream)
	ctx := h.base() // the app's lifecycle context: shutdown ends the wait

	safe.Go("webhook automation monitor", func() {
		defer h.AutomationEvents.Unsubscribe(in.workspaceID, stream, sub)
		resultCh <- h.awaitAutomationResult(ctx, in.workspaceID, name, sub)
	})

	select {
	case result := <-resultCh:
		if result != "" {
			h.replyToChat(in.connectorName, result)
		}
	case <-time.After(31 * time.Second):
		h.replyToChat(in.connectorName, "Automation completed, see Pulse for details.")
	}
}

// awaitAutomationResult waits for the automation's run to end and returns its output, a pointer to Pulse when it has
// none or takes longer than 30 seconds, or "" when ctx ends first.
func (h *WebhookHandler) awaitAutomationResult(ctx context.Context, workspaceID, name string, sub <-chan assistant.AgentEvent) string {
	timeout := time.After(30 * time.Second)
	for {
		select {
		case ev := <-sub:
			if msg, ok := ev.Payload.(proxy.Message); ok && ev.Type == assistant.EventMessage && msg.Content == assistant.MsgExecutionComplete {
				return h.lastAutomationOutput(workspaceID, name)
			}
		case <-timeout:
			return "Automation started, see Pulse for results."
		case <-ctx.Done():
			return ""
		}
	}
}

// lastAutomationOutput is the output of the automation's last run, or a pointer to Pulse when there is none.
func (h *WebhookHandler) lastAutomationOutput(workspaceID, name string) string {
	if state, err := h.Persistence.ReadState(workspaceID); err == nil {
		if run, ok := state.LastRuns[name]; ok && run.Output != "" {
			return run.Output
		}
	}
	return "Automation completed, see Pulse for details."
}

// handleAgentMessage runs the agent for an inbound message.
func (h *WebhookHandler) handleAgentMessage(in inbound, message string) {
	h.startAgentTurn(in, commands.TurnSpec{Message: message})
}

// startAgentTurn runs a turn for an inbound message in a goroutine. Each message
// gets a fresh conversation via webhookSessionKey so the agent never inherits
// prior run history. The webhook HTTP response is sent immediately so Telegram
// does not timeout; the reply is delivered via the connector's sendMessage API
// when execution completes.
func (h *WebhookHandler) startAgentTurn(in inbound, turn commands.TurnSpec) {
	h.Logger.Info("webhook agent request", "workspace", in.workspaceID, "connector", in.connectorName, "agent", turn.Agent)
	payload := h.agentRequest(in, turn)
	safe.Go("webhook agent reply", func() { h.runAgentReply(in.connectorName, in.connectorType, payload) })
}

// agentRequest is the chat turn of an inbound message: the turn's message, agent and helpers, in a fresh conversation.
func (h *WebhookHandler) agentRequest(in inbound, turn commands.TurnSpec) *chat.Request {
	return &chat.Request{
		WorkspaceID:    in.workspaceID,
		ConversationID: webhookSessionKey(in.connectorType, in.chatID),
		Message:        turn.Message,
		Timezone:       h.agentTimezone(),
		Agent:          turn.Agent,
		UseHelpers:     turn.UseHelpers,
		// No hardcoded ExcludeTools here — the exposed tool schema is derived
		// from guardrail policy (DisabledToolNames) at the agent narrow waist,
		// so a statically-disabled tool (e.g. notify_user with Communication
		// disabled) is never advertised regardless of channel.
	}
}

// agentRunContext is the context of a connector-originated run: it records which
// connector the message came from so a reminder asked for there is answered there.
// It derives from the app's lifecycle context, so shutdown ends the run.
func (h *WebhookHandler) agentRunContext(connectorType string) context.Context {
	return models.WithOriginConnector(h.base(), connectorType)
}

// runAgentReply runs the message as a chat turn and sends the answer back via the connector.
func (h *WebhookHandler) runAgentReply(connectorName, connectorType string, payload *chat.Request) {
	result, err := h.Turns.Run(h.agentRunContext(connectorType), payload, h.Logger)
	if err != nil {
		h.Logger.Error("webhook agent execution failed", "error", err)
		return
	}
	if result.Reply != "" {
		h.replyToChat(connectorName, result.Reply)
	}
}

// replyToChat sends a message back through the originating connector.
// The connector owns all platform-specific logic via the Connector interface.
func (h *WebhookHandler) replyToChat(connectorName, message string) {
	h.reply(connectorName, message, false)
}

// replyPlainToChat is replyToChat for text that holds the user's own words (a
// reminder's message): a connector that parses markup sends it as typed.
func (h *WebhookHandler) replyPlainToChat(connectorName, message string) {
	h.reply(connectorName, message, true)
}

func (h *WebhookHandler) reply(connectorName, message string, plain bool) {
	conn, ok := h.CommTools.GetByName(connectorName)
	if !ok {
		h.Logger.Warn("no connector registered", "connector", connectorName)
		return
	}
	send := conn.Send
	if p, isPlain := conn.(tools.PlainSender); plain && isPlain {
		send = p.SendPlain
	}
	ctx, cancel := context.WithTimeout(h.base(), replySendTimeout)
	defer cancel()
	if err := send(ctx, message); err != nil {
		h.Logger.Error("webhook reply failed", "connector", connectorName, "error", err)
	}
}

// webhookSessionKey builds a unique conversation ID per inbound webhook
// message.  The timestamp suffix guarantees a fresh session every time so the
// agent never inherits prior run history (which confused models such as Qwen
// into re-emitting previous answers).  Prior runs persist in storage and stay
// visible in the assistant history panel.  The "wb_{platformType}_" prefix is
// detected by the frontend to group sessions by source.
func webhookSessionKey(platformType, chatID string) string {
	return fmt.Sprintf("wb_%s_%s_%s", platformType, chatID, time.Now().UTC().Format("20060102T150405Z"))
}

// ---- Platform-specific parsing ----

type webhookPayload struct {
	Message string
	ChatID  string
}

func parseInboundMessage(connectorType string, r *http.Request) (message, chatID string, err error) {
	switch connectorType {
	case models.ConnectorTypeTelegram:
		return parseTelegramWebhook(r)
	default:
		return "", "", fmt.Errorf("unsupported connector type for inbound: %s", connectorType)
	}
}

func parseTelegramWebhook(r *http.Request) (message, chatID string, err error) {
	body, readErr := io.ReadAll(io.LimitReader(r.Body, 65536))
	if readErr != nil {
		return "", "", fmt.Errorf("failed to read request body: %w", readErr)
	}

	var payload struct {
		Message struct {
			Text string `json:"text"`
			Chat struct {
				ID int64 `json:"id"`
			} `json:"chat"`
		} `json:"message"`
	}
	if parseErr := json.Unmarshal(body, &payload); parseErr != nil {
		return "", "", fmt.Errorf("invalid telegram webhook payload: %w", parseErr)
	}

	text := strings.TrimSpace(payload.Message.Text)
	chatIDStr := fmt.Sprintf("%d", payload.Message.Chat.ID)
	return text, chatIDStr, nil
}
