package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/chat"
	"llm-proxy/internal/core/commands"
	"llm-proxy/internal/core/eventbus"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/internal/platform/ratelimiter"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
	"llm-proxy/utils"
)

func TestWebhookSessionKey_Format(t *testing.T) {
	key := webhookSessionKey("telegram", "8699725510")
	parts := strings.Split(key, "_")
	if len(parts) != 4 {
		t.Fatalf("expected 4 parts, got %d: %s", len(parts), key)
	}
	if parts[0] != "wb" || parts[1] != "telegram" || parts[2] != "8699725510" {
		t.Errorf("unexpected format: %s", key)
	}
	// ISO UTC timestamp suffix is 16 chars: 20060102T150405Z
	if len(parts[3]) != 16 {
		t.Errorf("expected 16-char timestamp suffix, got %d: %q", len(parts[3]), parts[3])
	}
}

func TestWebhookHandler_AgentTimezone(t *testing.T) {
	cases := []struct {
		name string
		fn   func() string
		want string
	}{
		{"no provider", nil, "UTC"},
		{"unset", func() string { return "" }, "UTC"},
		{"valid owner zone", func() string { return "Europe/London" }, "Europe/London"},
		{"invalid owner zone falls back", func() string { return "Mars/Base" }, "UTC"},
	}
	for _, tc := range cases {
		h := &WebhookHandler{OwnerTimezone: tc.fn}
		if got := h.agentTimezone(); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAgentRunContext_CarriesTheConnectorType(t *testing.T) {
	if got := models.OriginConnector((&WebhookHandler{}).agentRunContext("telegram")); got != "telegram" {
		t.Fatalf("origin = %q, want telegram", got)
	}
}

func TestWebhookHandler_PlainTextIsNotACommand(t *testing.T) {
	h := &WebhookHandler{Commands: commands.New(zoneEcho())}
	in := inbound{workspaceID: "ws", connectorName: "tg", connectorType: "telegram", chatID: "42"}
	if h.handleCommand(in, "what is the weather") {
		t.Error("plain text must go to the assistant")
	}
	if (&WebhookHandler{}).handleCommand(in, "/remind x") {
		t.Error("a handler with no registry handles nothing")
	}
}

// fakeTurns answers a connector message with a fixed turn result and records the request it was given. ran, when
// set, is closed once a turn ran (a command's turn runs in a goroutine).
type fakeTurns struct {
	result chat.ExecuteResult
	err    error
	got    *chat.Request
	origin string
	ran    chan struct{}
}

func (f *fakeTurns) Run(ctx context.Context, req *chat.Request, _ logging.Logger) (chat.ExecuteResult, error) {
	f.got = req
	f.origin = models.OriginConnector(ctx)
	if f.ran != nil {
		close(f.ran)
	}
	return f.result, f.err
}

// turnCommand is a turn command that asks the "research" agent, with helpers, and says so first.
func turnCommand() commands.Command {
	return commands.Command{
		Name: "research", Usage: "/research <question>",
		Turn: func(_ context.Context, r commands.Request) (commands.TurnStart, error) {
			if r.Args == "" {
				return commands.TurnStart{}, errors.New("ask a question after /research")
			}
			return commands.TurnStart{Spec: commands.TurnSpec{Message: r.Args, Agent: "research", UseHelpers: true}, Note: "a note"}, nil
		},
	}
}

// A turn command from a connector starts its turn the way any message does: the agent and helpers ride on the
// request, the note goes to the chat first and the answer after.
func TestWebhookHandler_TurnCommandRunsItsTurn(t *testing.T) {
	turns := &fakeTurns{result: chat.ExecuteResult{Reply: "the answer"}, ran: make(chan struct{})}
	conn := &sentTo{}
	comm := tools.NewCommunicationTools()
	comm.AddConnector("tg", "telegram", conn)
	h := &WebhookHandler{Commands: commands.New(turnCommand()), Turns: turns, CommTools: comm, Logger: logging.NewNopLogger()}

	if !h.handleCommand(inbound{workspaceID: "ws", connectorName: "tg", connectorType: "telegram", chatID: "42"}, "/research compare Go and Rust") {
		t.Fatal("a turn command is a command")
	}
	select {
	case <-turns.ran:
	case <-time.After(2 * time.Second):
		t.Fatal("the turn never ran")
	}
	got := turns.got
	if got.Message != "compare Go and Rust" || got.Agent != "research" || !got.UseHelpers || got.WorkspaceID != "ws" || got.ConversationID == "" {
		t.Errorf("turn request = %+v", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(conn.sentMessages()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if sent := conn.sentMessages(); len(sent) != 2 || sent[0] != "a note" || sent[1] != "the answer" {
		t.Errorf("connector was sent %q, want the note then the answer", sent)
	}
}

// A refused turn command answers why and starts nothing.
func TestWebhookHandler_RefusedTurnCommandStartsNothing(t *testing.T) {
	turns := &fakeTurns{}
	conn := &sentTo{}
	comm := tools.NewCommunicationTools()
	comm.AddConnector("tg", "telegram", conn)
	h := &WebhookHandler{Commands: commands.New(turnCommand()), Turns: turns, CommTools: comm, Logger: logging.NewNopLogger()}

	h.handleCommand(inbound{workspaceID: "ws", connectorName: "tg", connectorType: "telegram"}, "/research")
	if sent := conn.sentMessages(); len(sent) != 1 || !strings.Contains(sent[0], "ask a question") {
		t.Errorf("connector was sent %q, want the refusal", sent)
	}
	if turns.got != nil {
		t.Errorf("a refused command started a turn: %+v", turns.got)
	}
}

// sentTo is a connector that records what it was asked to send. A command's turn sends from a goroutine, so reads go
// through sentMessages.
type sentTo struct {
	mu   sync.Mutex
	sent []string
}

func (s *sentTo) Send(_ context.Context, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, message)
	return nil
}

func (s *sentTo) sentMessages() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.sent...)
}
func (s *sentTo) Name() string { return "recorder" }

// The answer of a turn started by a connector message goes back through that connector, and the turn is told which
// connector it came from. Before this was tested, the reply was read from a map the typed result never was, so a
// connector's agent answers were dropped.
func TestWebhookHandler_AgentAnswerGoesBackToTheConnector(t *testing.T) {
	turns := &fakeTurns{result: chat.ExecuteResult{Reply: "Go 1.27.3, released 2026-10-19."}}
	conn := &sentTo{}
	comm := tools.NewCommunicationTools()
	comm.AddConnector("tg", "telegram", conn)
	h := &WebhookHandler{Turns: turns, CommTools: comm, Logger: logging.NewNopLogger()}

	h.runAgentReply("tg", "telegram", &chat.Request{WorkspaceID: "ws", Message: "latest Go?"})

	if len(conn.sent) != 1 || conn.sent[0] != "Go 1.27.3, released 2026-10-19." {
		t.Errorf("connector was sent %q, want the turn's answer once", conn.sent)
	}
	if turns.origin != "telegram" || turns.got.Message != "latest Go?" {
		t.Errorf("the turn got origin %q and %+v", turns.origin, turns.got)
	}
}

func TestWebhookHandler_NoAnswerSendsNothing(t *testing.T) {
	for name, turns := range map[string]*fakeTurns{
		"an empty answer (a cancelled or unadmitted turn)": {},
		"a failed turn": {err: errors.New("model unavailable")},
	} {
		conn := &sentTo{}
		comm := tools.NewCommunicationTools()
		comm.AddConnector("tg", "telegram", conn)
		h := &WebhookHandler{Turns: turns, CommTools: comm, Logger: logging.NewNopLogger()}
		h.runAgentReply("tg", "telegram", &chat.Request{WorkspaceID: "ws", Message: "hi"})
		if len(conn.sent) != 0 {
			t.Errorf("%s: sent %q, want nothing", name, conn.sent)
		}
	}
}

// startCommand is a /run-like command that "starts" the named automation and says so.
func startCommand() commands.Command {
	return commands.Command{
		Name: "run", Usage: "/run <automation>",
		Start: func(_ context.Context, r commands.Request) (commands.Started, error) {
			return commands.Started{Text: "Running '" + r.Args + "'...", Automation: r.Args}, nil
		},
	}
}

// /run from a connector: the command's line goes to the chat, then the automation's result when its run ends.
func TestWebhookHandler_RunCommandSendsTheAutomationsResult(t *testing.T) {
	tmp := t.TempDir()
	pm := persistence.NewWorkspaceManager(storage.NewPathResolver(tmp, tmp, tmp))
	if err := pm.WriteState("ws", &models.AgentState{LastRuns: map[string]*models.AutomationRun{"news": {Output: "the news report"}}}); err != nil {
		t.Fatal(err)
	}
	bus := eventbus.NewBus()
	conn := &sentTo{}
	comm := tools.NewCommunicationTools()
	comm.AddConnector("tg", "telegram", conn)
	h := &WebhookHandler{Commands: commands.New(startCommand()), AutomationEvents: bus, Persistence: pm, CommTools: comm, Logger: logging.NewNopLogger()}

	stream := assistant.AutomationStream("news")
	go func() { // the run ends once the handler is listening for it
		for bus.SubscriberCount("ws", stream) == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		bus.Publish("ws", assistant.AgentEvent{Type: assistant.EventMessage, Automation: "news",
			Payload: proxy.Message{Role: proxy.AssistantRole, Content: assistant.MsgExecutionComplete}})
	}()
	if !h.handleCommand(inbound{workspaceID: "ws", connectorName: "tg", connectorType: "telegram"}, "/run news") {
		t.Fatal("/run is a command")
	}
	if sent := conn.sentMessages(); len(sent) != 2 || sent[0] != "Running 'news'..." || sent[1] != "the news report" {
		t.Errorf("connector was sent %q, want the start line then the report", sent)
	}
}

// webhookCall posts an empty Telegram update to the connector's webhook with the given secret header.
func webhookCall(cfg models.ConnectorConfig, header, secret string) *httptest.ResponseRecorder {
	reg := models.RegistryData{Communication: models.CommunicationConfig{Connectors: map[string]models.ConnectorConfig{"tg": cfg}}}
	h := &WebhookHandler{Registry: func() models.RegistryData { return reg }, Logger: logging.NewNopLogger()}
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/webhooks/{connector_name}", h)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/tg", strings.NewReader("{}"))
	if header != "" {
		req.Header.Set(header, secret)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// An enabled connector with no webhook secret accepts nothing: an open endpoint would let anyone who finds the URL
// start agent runs.
func TestWebhookHandler_ConnectorWithoutSecretRefusesEveryCall(t *testing.T) {
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Enabled: true, Settings: map[string]string{"workspace_id": "ws"}}
	for _, header := range []string{"", "X-Webhook-Token", "X-Telegram-Bot-Api-Secret-Token"} {
		if rec := webhookCall(cfg, header, ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("header %q: status = %d, want 401", header, rec.Code)
		}
	}
}

func TestWebhookHandler_SecretIsChecked(t *testing.T) {
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Enabled: true, Settings: map[string]string{"workspace_id": "ws", "webhook_token": "s3cret"}}
	cases := []struct {
		name, header, secret string
		want                 int
	}{
		{"none sent", "", "", http.StatusUnauthorized},
		{"wrong", "X-Webhook-Token", "nope", http.StatusUnauthorized},
		{"right, own header", "X-Webhook-Token", "s3cret", http.StatusOK},
		{"right, Telegram header", "X-Telegram-Bot-Api-Secret-Token", "s3cret", http.StatusOK},
	}
	for _, tc := range cases {
		if rec := webhookCall(cfg, tc.header, tc.secret); rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}

func TestWebhookHandler_DisabledConnectorIsNotFound(t *testing.T) {
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Settings: map[string]string{"webhook_token": "s3cret"}}
	if rec := webhookCall(cfg, "X-Webhook-Token", "s3cret"); rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

// While lock down is on a connector's message is answered and dropped, never run: the platform gets a success so it does not
// retry, and nothing reaches the agent.
func TestWebhookHandler_LockDownDropsInboundMessages(t *testing.T) {
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Enabled: true,
		Settings: map[string]string{"workspace_id": "ws", models.ConnectorSettingWebhookToken: "s3cret"}}
	reg := models.RegistryData{Communication: models.CommunicationConfig{Connectors: map[string]models.ConnectorConfig{"tg": cfg}}}
	turns := &fakeTurns{}
	h := &WebhookHandler{Registry: func() models.RegistryData { return reg }, Logger: logging.NewNopLogger(), Turns: turns,
		LockedDown: func() bool { return true }}
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/webhooks/{connector_name}", h)
	body := `{"message":{"text":"hello","chat":{"id":42}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/tg", strings.NewReader(body))
	req.Header.Set("X-Webhook-Token", "s3cret")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "locked_down") || turns.got != nil {
		t.Errorf("status %d body %q ran=%v; want a dropped message", rec.Code, rec.Body.String(), turns.got != nil)
	}
}

// ctxTurns records the context a connector's turn ran with.
type ctxTurns struct{ ctx context.Context }

func (f *ctxTurns) Run(ctx context.Context, _ *chat.Request, _ logging.Logger) (chat.ExecuteResult, error) {
	f.ctx = ctx
	return chat.ExecuteResult{}, nil
}

// deadlineConn records whether a send was given a deadline.
type deadlineConn struct{ hadDeadline bool }

func (d *deadlineConn) Send(ctx context.Context, _ string) error {
	_, d.hadDeadline = ctx.Deadline()
	return nil
}
func (d *deadlineConn) Name() string { return "deadline" }

// A connector's turn ends with the app: shutdown (or a Restart) cancels it instead of leaving it running untethered.
// It still carries the connector it came from.
func TestWebhookHandler_TurnEndsWithTheApp(t *testing.T) {
	root, stop := context.WithCancel(context.Background())
	turns := &ctxTurns{}
	h := &WebhookHandler{Turns: turns, CommTools: tools.NewCommunicationTools(), Logger: logging.NewNopLogger(), Root: func() context.Context { return root }}

	h.runAgentReply("tg", "telegram", &chat.Request{WorkspaceID: "ws", Message: "hi"})
	if turns.ctx == nil || models.OriginConnector(turns.ctx) != "telegram" {
		t.Fatalf("the turn must run with the connector's origin, got %v", turns.ctx)
	}
	stop()
	select {
	case <-turns.ctx.Done():
	default:
		t.Fatal("ending the app's context must end a connector's turn")
	}
}

// A reply to a connector has a deadline: a connector that never answers cannot hold the goroutine forever.
func TestWebhookHandler_ReplyHasADeadline(t *testing.T) {
	conn := &deadlineConn{}
	comm := tools.NewCommunicationTools()
	comm.AddConnector("tg", "telegram", conn)
	h := &WebhookHandler{CommTools: comm, Logger: logging.NewNopLogger()}
	h.replyToChat("tg", "hello")
	if !conn.hadDeadline {
		t.Fatal("a connector send must carry a deadline")
	}
}

// senderCall posts a Telegram text message from chat `from`, with the right secret, to a connector whose configured
// chat is `configured` ("" leaves chat_id unset). It returns the response and what the agent was asked to run.
func senderCall(t *testing.T, configured string, from int64) (*httptest.ResponseRecorder, *fakeTurns) {
	t.Helper()
	// In a private chat the person's user ID is the chat's own ID.
	return senderCallAs(t, configured, "", from, from)
}

// senderCallAs is senderCall with the connector's owner_user_id setting ("" leaves it unset) and the sending user's ID.
func senderCallAs(t *testing.T, configured, ownerUserID string, from, user int64) (*httptest.ResponseRecorder, *fakeTurns) {
	t.Helper()
	settings := map[string]string{"workspace_id": "ws", models.ConnectorSettingWebhookToken: "s3cret"}
	if configured != "" {
		settings["chat_id"] = configured
	}
	if ownerUserID != "" {
		settings["owner_user_id"] = ownerUserID
	}
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Enabled: true, Settings: settings}
	reg := models.RegistryData{Communication: models.CommunicationConfig{Connectors: map[string]models.ConnectorConfig{"tg": cfg}}}
	turns := &fakeTurns{ran: make(chan struct{})}
	h := &WebhookHandler{Registry: func() models.RegistryData { return reg }, Logger: logging.NewNopLogger(), Turns: turns,
		CommTools: tools.NewCommunicationTools()}
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/webhooks/{connector_name}", h)
	body := fmt.Sprintf(`{"message":{"text":"hello","from":{"id":%d},"chat":{"id":%d}}}`, user, from)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/tg", strings.NewReader(body))
	req.Header.Set("X-Webhook-Token", "s3cret")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec, turns
}

// The secret proves a request came from Telegram, not who wrote the message: anyone who finds the bot can message it.
// Only the connector's own chat reaches the agent; any other sender is acknowledged (so Telegram does not retry) and
// dropped, and nothing is sent back, because a connector sends to its configured chat, never to the sender.
func TestWebhookHandler_OnlyTheConfiguredChatReachesTheAgent(t *testing.T) {
	cases := []struct {
		name       string
		configured string
		from       int64
		wantRun    bool
	}{
		{"the configured chat", "42", 42, true},
		{"another chat", "42", 43, false},
		{"a configured chat that only starts the same", "42", 421, false},
		{"no chat configured refuses everyone", "", 42, false},
		{"a group (negative id) with no owner_user_id: any member could use it", "-1001", -1001, false},
		{"an update with no message (chat 0)", "42", 0, false},
	}
	for _, tc := range cases {
		rec, turns := senderCall(t, tc.configured, tc.from)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200 so Telegram does not retry", tc.name, rec.Code)
		}
		ran := false
		select {
		case <-turns.ran:
			ran = true
		case <-time.After(150 * time.Millisecond):
		}
		if ran != tc.wantRun {
			t.Errorf("%s: agent ran = %v, want %v", tc.name, ran, tc.wantRun)
		}
	}
}

// limitRig is a connector for chat 42 with a real rate limiter and a warning counter; call posts a text message with the given secret
// from a chat and user, and answers the status.
func limitRig(t *testing.T) (call func(secret string, chat, user int64) int, logs *warnCounter) {
	t.Helper()
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Enabled: true,
		Settings: map[string]string{"workspace_id": "ws", "chat_id": "42", models.ConnectorSettingWebhookToken: "s3cret"}}
	reg := models.RegistryData{Communication: models.CommunicationConfig{Connectors: map[string]models.ConnectorConfig{"tg": cfg}}}
	logs = &warnCounter{NopLogger: logging.NewNopLogger()}
	h := &WebhookHandler{Registry: func() models.RegistryData { return reg }, Logger: logs, Limiter: ratelimiter.NewLimiter(utils.NewRealClock()),
		Turns: &fakeTurns{ran: make(chan struct{}, 8)}, CommTools: tools.NewCommunicationTools()}
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/webhooks/{connector_name}", h)
	return func(secret string, chat, user int64) int {
		body := fmt.Sprintf(`{"message":{"text":"hello","from":{"id":%d},"chat":{"id":%d}}}`, user, chat)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/tg", strings.NewReader(body))
		req.Header.Set("X-Webhook-Token", secret)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}, logs
}

// The endpoint may be reached from outside the LAN, so neither a call without the secret nor a message from a stranger who does carry it
// (anyone who finds the bot) may spend the connector's rate budget: the flood would otherwise answer the owner's real messages with 429.
func TestWebhookHandler_StrangersDoNotSpendTheOwnersRateLimit(t *testing.T) {
	call, _ := limitRig(t)
	for i := 0; i < 5; i++ {
		if got := call("guess", 42, 42); got != http.StatusUnauthorized {
			t.Fatalf("call %d without the secret: status = %d, want 401", i, got)
		}
		if got := call("s3cret", 43, 43); got != http.StatusOK {
			t.Fatalf("stranger %d with the secret: status = %d, want 200 (ignored)", i, got)
		}
	}
	if got := call("s3cret", 42, 42); got != http.StatusOK {
		t.Errorf("owner call after the flood: status = %d, want 200", got)
	}
	if got := call("s3cret", 42, 42); got != http.StatusTooManyRequests {
		t.Errorf("second owner call within the interval: status = %d, want 429 (the limit still applies to the owner)", got)
	}
}

// A stranger's message is answered 200 every time but logs at most one warning a while,.
func TestWebhookHandler_StrangerMessagesLogABoundedNumberOfWarnings(t *testing.T) {
	call, logs := limitRig(t)
	for i := int64(0); i < 50; i++ {
		if got := call("s3cret", 1000+i, 1000+i); got != http.StatusOK {
			t.Fatalf("stranger %d: status = %d, want 200", i, got)
		}
	}
	if logs.warns != 1 {
		t.Errorf("%d warnings for 50 strangers, want 1", logs.warns)
	}
}

// warnCounter counts the warnings it is given and drops everything else.
type warnCounter struct {
	*logging.NopLogger
	mu    sync.Mutex
	warns int
}

func (w *warnCounter) Warn(string, ...any) { w.mu.Lock(); w.warns++; w.mu.Unlock() }

// A call without the secret answers 401 every time but writes at most one warning a while per connector, so a flood
// through a public URL cannot fill the log.
func TestWebhookHandler_CallsWithoutTheSecretLogABoundedNumberOfWarnings(t *testing.T) {
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Enabled: true,
		Settings: map[string]string{"workspace_id": "ws", models.ConnectorSettingWebhookToken: "s3cret"}}
	reg := models.RegistryData{Communication: models.CommunicationConfig{Connectors: map[string]models.ConnectorConfig{"tg": cfg}}}
	logs := &warnCounter{NopLogger: logging.NewNopLogger()}
	h := &WebhookHandler{Registry: func() models.RegistryData { return reg }, Logger: logs, Limiter: ratelimiter.NewLimiter(utils.NewRealClock())}
	for i := 0; i < 50; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/tg", strings.NewReader("{}"))
		req.SetPathValue("connector_name", "tg")
		req.Header.Set("X-Webhook-Token", "guess")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("call %d: status = %d, want 401", i, rec.Code)
		}
	}
	if logs.warns != 1 {
		t.Errorf("%d warnings for 50 calls without the secret, want 1", logs.warns)
	}
}

// A group's chat ID names the group, not the person: every member would pass the chat check. A connector for a group
// therefore needs owner_user_id and only that user's messages run; a private chat is unaffected unless it is set too.
func TestWebhookHandler_OnlyTheOwnerUserReachesTheAgentFromAGroup(t *testing.T) {
	cases := []struct {
		name       string
		configured string
		owner      string
		from, user int64
		wantRun    bool
	}{
		{"group, the owner", "-1001", "5", -1001, 5, true},
		{"group, another member", "-1001", "5", -1001, 6, false},
		{"group, no owner set", "-1001", "", -1001, 5, false},
		{"group, owner set but the message has no sender", "-1001", "5", -1001, 0, false},
		{"private chat, no owner set", "42", "", 42, 42, true},
		{"private chat, owner set and it is them", "42", "42", 42, 42, true},
		{"private chat, owner set to someone else", "42", "5", 42, 42, false},
	}
	for _, tc := range cases {
		rec, turns := senderCallAs(t, tc.configured, tc.owner, tc.from, tc.user)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200 so Telegram does not retry", tc.name, rec.Code)
		}
		ran := false
		select {
		case <-turns.ran:
			ran = true
		case <-time.After(150 * time.Millisecond):
		}
		if ran != tc.wantRun {
			t.Errorf("%s: agent ran = %v, want %v", tc.name, ran, tc.wantRun)
		}
	}
}

// Presence routing reads this: only a message from the owner (the configured chat, past the secret and the rate limit) says which
// connector the owner is on. A stranger holding the secret, or a call without it, must not move the owner's notices.
func TestWebhookHandler_OnlyTheOwnersMessageNotesPresence(t *testing.T) {
	cfg := models.ConnectorConfig{Type: models.ConnectorTypeTelegram, Enabled: true,
		Settings: map[string]string{"workspace_id": "ws", "chat_id": "42", models.ConnectorSettingWebhookToken: "s3cret"}}
	reg := models.RegistryData{Communication: models.CommunicationConfig{Connectors: map[string]models.ConnectorConfig{"tg": cfg}}}
	var seen []string
	h := &WebhookHandler{Registry: func() models.RegistryData { return reg }, Logger: logging.NewNopLogger(), Limiter: ratelimiter.NewLimiter(utils.NewRealClock()),
		Turns: &fakeTurns{ran: make(chan struct{}, 8)}, CommTools: tools.NewCommunicationTools(), OwnerSeen: func(name string) { seen = append(seen, name) }}
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/webhooks/{connector_name}", h)
	post := func(secret string, chat int64) {
		body := fmt.Sprintf(`{"message":{"text":"hello","from":{"id":%d},"chat":{"id":%d}}}`, chat, chat)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/tg", strings.NewReader(body))
		req.Header.Set("X-Webhook-Token", secret)
		mux.ServeHTTP(httptest.NewRecorder(), req)
	}
	post("guess", 42)
	post("s3cret", 43)
	if len(seen) != 0 {
		t.Fatalf("presence noted for a non-owner: %v", seen)
	}
	post("s3cret", 42)
	if len(seen) != 1 || seen[0] != "tg" {
		t.Errorf("seen = %v, want [tg]", seen)
	}
}
