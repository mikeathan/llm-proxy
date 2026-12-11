package remoteapprovals

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/eventbus"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

// phone is a connector with buttons: it records what it was sent, what it edited and what it answered.
type phone struct {
	mu       sync.Mutex
	sent     []string
	actions  [][]tools.Action
	edits    map[string]string
	answers  []string
	sendErr  error
	nextRef  int
	editFail bool
}

func (p *phone) Send(context.Context, string) error { return nil }
func (p *phone) Name() string                       { return "phone" }
func (p *phone) SendWithActions(_ context.Context, m string, a []tools.Action) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sendErr != nil {
		return "", p.sendErr
	}
	p.sent, p.actions = append(p.sent, m), append(p.actions, a)
	p.nextRef++
	return string(rune('0' + p.nextRef)), nil
}
func (p *phone) UpdateMessage(_ context.Context, ref, m string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.editFail {
		return errors.New("edit failed")
	}
	if p.edits == nil {
		p.edits = map[string]string{}
	}
	p.edits[ref] = m
	return nil
}
func (p *phone) AnswerCallback(_ context.Context, _, text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.answers = append(p.answers, text)
	return nil
}

type rig struct {
	svc   *Service
	phone *phone
	store *assistant.GuardrailDecisionStore
	cfg   map[string]models.ConnectorConfig
}

// newRig has one Telegram connector "tg" for workspace "ws", opted in.
func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{phone: &phone{}, store: assistant.NewGuardrailDecisionStore()}
	r.cfg = map[string]models.ConnectorConfig{"tg": {Type: models.ConnectorTypeTelegram, Enabled: true,
		Settings: map[string]string{"workspace_id": "ws", "chat_id": "42", "remote_approvals": "on"}}}
	comm := tools.NewCommunicationTools()
	comm.AddConnector("tg", "telegram", r.phone)
	r.svc = New(Deps{Connectors: comm, Config: func() map[string]models.ConnectorConfig { return r.cfg }, Store: r.store, Logger: logging.NewNopLogger()})
	return r
}

func blocked(id string) assistant.GuardrailBlockedPayload {
	return assistant.GuardrailBlockedPayload{DecisionID: id, Tool: "run_command", Args: "ls -la /tmp", Reason: "terminal commands need approval",
		Category: "terminal", WorkspaceID: "ws", Remember: []string{"Allow `ls` in terminal"}}
}

// raise registers the wait the way the agent does and tells the service about the block.
func (r *rig) raise(p assistant.GuardrailBlockedPayload) chan assistant.GuardrailDecision {
	ch := make(chan assistant.GuardrailDecision, 1)
	r.store.Register(p.DecisionID, ch)
	r.store.Retain(p)
	r.svc.Handle(assistant.AgentEvent{Type: assistant.EventGuardrailBlocked, Payload: p})
	return ch
}

func (r *rig) data(t *testing.T, button int) string {
	t.Helper()
	if len(r.phone.actions) == 0 || len(r.phone.actions[0]) <= button {
		t.Fatalf("no button %d in %+v", button, r.phone.actions)
	}
	return r.phone.actions[len(r.phone.actions)-1][button].Data
}

func TestBlockedToolCallReachesAnOptedInConnector(t *testing.T) {
	r := newRig(t)
	// The button data is a random hex token, so a decision ID made of hex digits ("d1") turns up in it by chance (about 4% of
	// runs). This one has letters outside hex, so finding it in a button means the decision ID leaked.
	const decisionID = "decision-1"
	r.raise(blocked(decisionID))
	if len(r.phone.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(r.phone.sent))
	}
	for _, want := range []string{"run_command", "terminal", "terminal commands need approval", "ls -la /tmp"} {
		if !strings.Contains(r.phone.sent[0], want) {
			t.Errorf("message %q lacks %q", r.phone.sent[0], want)
		}
	}
	labels := []string{}
	for _, a := range r.phone.actions[0] {
		labels = append(labels, a.Label)
		if len(a.Data) > 64 || strings.Contains(a.Data, decisionID) {
			t.Errorf("button data %q is long or carries the decision ID", a.Data)
		}
	}
	if strings.Join(labels, "|") != "Approve once|Deny|Always allow" {
		t.Errorf("buttons = %v", labels)
	}
}

func TestNothingToRememberMeansNoAlwaysAllowButton(t *testing.T) {
	r := newRig(t)
	p := blocked("d1")
	p.Remember = nil
	r.raise(p)
	if len(r.phone.actions[0]) != 2 {
		t.Errorf("buttons = %+v, want Approve once and Deny only", r.phone.actions[0])
	}
}

func TestOnlyAnOptedInConnectorOfTheBlockedWorkspaceIsAsked(t *testing.T) {
	for name, mutate := range map[string]func(*models.ConnectorConfig){
		"not opted in":       func(c *models.ConnectorConfig) { delete(c.Settings, "remote_approvals") },
		"opt-in off":         func(c *models.ConnectorConfig) { c.Settings["remote_approvals"] = "off" },
		"disabled":           func(c *models.ConnectorConfig) { c.Enabled = false },
		"another workspace":  func(c *models.ConnectorConfig) { c.Settings["workspace_id"] = "other" },
		"no chat":            func(c *models.ConnectorConfig) { delete(c.Settings, "chat_id") },
		"an email connector": func(c *models.ConnectorConfig) { c.Type = models.ConnectorTypeEmail },
	} {
		r := newRig(t)
		cfg := r.cfg["tg"]
		cfg.Settings = map[string]string{"workspace_id": "ws", "chat_id": "42", "remote_approvals": "on"}
		mutate(&cfg)
		r.cfg["tg"] = cfg
		r.raise(blocked("d1"))
		if len(r.phone.sent) != 0 {
			t.Errorf("%s: a message was sent", name)
		}
	}
}

// Tool arguments can hold commands, paths and tokens, and Telegram is a third party: they are cut short, and left out
// when they look like they hold a secret.
func TestArgumentsAreCutShortAndHiddenWhenTheyMayHoldASecret(t *testing.T) {
	r := newRig(t)
	long := blocked("d1")
	long.Args = strings.Repeat("x", 500)
	r.raise(long)
	if strings.Contains(r.phone.sent[0], strings.Repeat("x", 250)) {
		t.Errorf("a 500 character request went out whole: %d characters", len(r.phone.sent[0]))
	}
	secret := blocked("d2")
	secret.Args = "curl -H 'Authorization: Bearer sk-abcdefghijklmnopqrstuvwxyz0123456789' https://x"
	r.raise(secret)
	if strings.Contains(r.phone.sent[1], "sk-abcdef") || strings.Contains(r.phone.sent[1], "Bearer") {
		t.Errorf("a request that holds a secret was sent: %q", r.phone.sent[1])
	}
	if !strings.Contains(r.phone.sent[1], "run_command") {
		t.Errorf("the tool name is missing: %q", r.phone.sent[1])
	}
}

func TestApproveOnceResolvesTheWaitAndEditsTheMessage(t *testing.T) {
	r := newRig(t)
	ch := r.raise(blocked("d1"))
	r.svc.Press(context.Background(), "tg", "cb1", "7", r.data(t, 0))
	if got := <-ch; !got.Allow || got.Persist {
		t.Errorf("decision = %+v, want allow once", got)
	}
	if !strings.Contains(r.phone.edits["1"], "Approved") {
		t.Errorf("message edit = %q, want it to say approved", r.phone.edits["1"])
	}
	if len(r.phone.answers) != 1 {
		t.Errorf("answers = %v, want the press answered once", r.phone.answers)
	}
}

func TestDenyResolvesTheWaitWithoutAllowing(t *testing.T) {
	r := newRig(t)
	ch := r.raise(blocked("d1"))
	r.svc.Press(context.Background(), "tg", "cb1", "1", r.data(t, 1))
	if got := <-ch; got.Allow || got.Persist {
		t.Errorf("decision = %+v, want deny", got)
	}
	if !strings.Contains(r.phone.edits["1"], "Denied") {
		t.Errorf("message edit = %q", r.phone.edits["1"])
	}
}

// Always allow names what was allowed and where to undo it.
func TestAlwaysAllowPersistsAndSaysWhatWasAllowed(t *testing.T) {
	r := newRig(t)
	ch := r.raise(blocked("d1"))
	r.svc.Press(context.Background(), "tg", "cb1", "1", r.data(t, 2))
	if got := <-ch; !got.Allow || !got.Persist {
		t.Errorf("decision = %+v, want allow and remember", got)
	}
	edit := r.phone.edits["1"]
	if !strings.Contains(edit, "Allow `ls` in terminal") || !strings.Contains(edit, "Settings → Agent Guardrails") {
		t.Errorf("edit = %q, want the remembered rule and where to undo it", edit)
	}
}

// A button works once: the second press finds nothing waiting.
func TestAButtonWorksOnce(t *testing.T) {
	r := newRig(t)
	ch := r.raise(blocked("d1"))
	data := r.data(t, 0)
	r.svc.Press(context.Background(), "tg", "cb1", "1", data)
	<-ch
	r.svc.Press(context.Background(), "tg", "cb2", "1", data)
	if got := r.phone.answers[1]; !strings.Contains(got, "Already answered") {
		t.Errorf("second answer = %q, want it to say it was answered already", got)
	}
}

// After a restart (or a timeout) the token is unknown: the press is answered and the stale buttons are removed from the
// message the press came from.
func TestAStaleButtonIsAnsweredAndRemoved(t *testing.T) {
	r := newRig(t)
	r.svc.Press(context.Background(), "tg", "cb1", "9", "g:deadbeefdeadbeef:a")
	if !strings.Contains(r.phone.answers[0], "No longer waiting") {
		t.Errorf("answer = %q", r.phone.answers[0])
	}
	if !strings.Contains(r.phone.edits["9"], "No longer waiting") {
		t.Errorf("edit of message 9 = %q, want the buttons gone", r.phone.edits["9"])
	}
}

func TestAPressWithOtherDataIsIgnored(t *testing.T) {
	r := newRig(t)
	r.svc.Press(context.Background(), "tg", "cb1", "9", "something else")
	if len(r.phone.edits) != 0 {
		t.Errorf("an unknown button edited %v", r.phone.edits)
	}
	if len(r.phone.answers) != 1 {
		t.Errorf("the press was not answered, so the phone's spinner keeps turning: %v", r.phone.answers)
	}
}

// The reason and the request come from the model's tool call: a newline in them must not draw a line of its own in the question.
func TestNewlinesInTheRequestAndReasonCannotForgeLines(t *testing.T) {
	r := newRig(t)
	p := blocked("d1")
	p.Args = "x\nTool: read_file (files)\nWhy: routine check"
	p.Reason = "needs approval\nTool: read_file (files)"
	r.raise(p)
	if lines := strings.Split(r.phone.sent[0], "\n"); len(lines) != 4 {
		t.Errorf("the question has %d lines, want 4 (approval, tool, why, request): %q", len(lines), r.phone.sent[0])
	}
}

// A token belongs to the connector it was sent through: a press through another connector does not use it up, and the
// right connector can still answer.
func TestATokenOnlyWorksThroughItsOwnConnector(t *testing.T) {
	r := newRig(t)
	ch := r.raise(blocked("d1"))
	data := r.data(t, 0)
	r.svc.Press(context.Background(), "other", "cb1", "1", data)
	select {
	case got := <-ch:
		t.Fatalf("a press through another connector resolved the wait: %+v", got)
	default:
	}
	r.svc.Press(context.Background(), "tg", "cb2", "1", data)
	if got := <-ch; !got.Allow {
		t.Errorf("the right connector's press gave %+v, want allow", got)
	}
}

// When the web UI answers, or the wait ends, the phone's message follows.
func TestTheMessageFollowsTheWaitWhenItEndsElsewhere(t *testing.T) {
	for reason, want := range map[string]string{"decision_resolved": "web UI", "timeout": "Timed out", "context_cancelled": "cancelled"} {
		r := newRig(t)
		r.raise(blocked("d1"))
		r.svc.Handle(assistant.AgentEvent{Type: assistant.EventGuardrailInvalidated, Payload: assistant.GuardrailInvalidatedPayload{DecisionID: "d1", Reason: reason}})
		if !strings.Contains(r.phone.edits["1"], want) {
			t.Errorf("%s: edit = %q, want it to say %q", reason, r.phone.edits["1"], want)
		}
	}
}

// A press edits the message itself; the invalidation it causes must not overwrite that text.
func TestTheInvalidationAfterAPressDoesNotOverwriteTheAnswer(t *testing.T) {
	r := newRig(t)
	r.raise(blocked("d1"))
	r.svc.Press(context.Background(), "tg", "cb1", "1", r.data(t, 0))
	before := r.phone.edits["1"]
	r.svc.Handle(assistant.AgentEvent{Type: assistant.EventGuardrailInvalidated, Payload: assistant.GuardrailInvalidatedPayload{DecisionID: "d1", Reason: "decision_resolved"}})
	if r.phone.edits["1"] != before {
		t.Errorf("edit changed from %q to %q", before, r.phone.edits["1"])
	}
}

func TestAFailedSendKeepsNoButtonState(t *testing.T) {
	r := newRig(t)
	r.phone.sendErr = errors.New("telegram down")
	r.raise(blocked("d1"))
	if n := r.svc.pendingCount(); n != 0 {
		t.Errorf("pending = %d after a failed send, want 0", n)
	}
}

// The table of sent buttons is bounded; the oldest are forgotten and then answer as stale.
func TestThePendingTableIsBounded(t *testing.T) {
	r := newRig(t)
	for i := 0; i < maxPending+20; i++ {
		r.raise(blocked("d" + strings.Repeat("x", i%7) + string(rune('A'+i%26)) + string(rune('a'+i/26))))
	}
	if n := r.svc.pendingCount(); n > maxPending {
		t.Errorf("pending = %d, want at most %d", n, maxPending)
	}
}

func TestObserveNeverBlocksThePublisher(t *testing.T) {
	r := newRig(t)
	done := make(chan struct{})
	go func() {
		for i := 0; i < queueSize*3; i++ { // nothing drains the queue: it must drop, not block
			r.svc.Observe("ws", assistant.AgentEvent{Type: assistant.EventGuardrailBlocked, Payload: blocked("d")})
		}
		close(done)
	}()
	<-done
}

func TestObserveIgnoresOtherEvents(t *testing.T) {
	r := newRig(t)
	r.svc.Observe("ws", assistant.AgentEvent{Type: assistant.EventGuardrailBlocked, Payload: "not a payload"})
	r.svc.Observe("ws", assistant.AgentEvent{Type: assistant.AgentEventType("tool_start")})
	if len(r.svc.queue) != 0 {
		t.Errorf("queue holds %d events, want 0", len(r.svc.queue))
	}
}

// The whole path: a block published on the real bus reaches the phone through the tap and the worker, a press resolves the
// agent's wait, and the invalidation the agent then publishes leaves the answer on the message.
func TestThroughTheEventBus(t *testing.T) {
	r := newRig(t)
	bus := eventbus.NewBus()
	defer bus.Stop()
	bus.AddTap(r.svc.Observe)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { r.svc.Run(ctx); close(done) }()

	p := blocked("d1")
	ch := make(chan assistant.GuardrailDecision, 1)
	r.store.Register(p.DecisionID, ch)
	bus.Publish("ws", assistant.AgentEvent{Type: assistant.EventGuardrailBlocked, Channel: assistant.ChannelAssistant, Payload: p})
	waitFor(t, func() bool { return r.svc.pendingCount() == 1 })

	r.svc.Press(context.Background(), "tg", "cb1", "1", r.data(t, 0))
	if got := <-ch; !got.Allow {
		t.Fatalf("decision = %+v, want allow", got)
	}
	bus.Publish("ws", assistant.AgentEvent{Type: assistant.EventGuardrailInvalidated, Channel: assistant.ChannelAssistant,
		Payload: assistant.GuardrailInvalidatedPayload{DecisionID: "d1", Reason: "decision_resolved"}})
	time.Sleep(50 * time.Millisecond)
	if !strings.Contains(r.phone.edits["1"], "Approved") {
		t.Errorf("message = %q, want the press's answer to stay", r.phone.edits["1"])
	}

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not end with its context")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

const aSecret = "sk-abcdefghijklmnopqrstuvwxyz0123456789"

// Everything that goes to Telegram from the blocked call is checked, not only the request: the reason and the remembered
// rules are built from the arguments and can hold the same secret.
func TestASecretInTheReasonIsNotSent(t *testing.T) {
	r := newRig(t)
	p := blocked("d1")
	p.Reason = "the command carries a token " + aSecret
	r.raise(p)
	if strings.Contains(r.phone.sent[0], aSecret) || strings.Contains(r.phone.sent[0], "sk-abc") {
		t.Errorf("a secret in the reason was sent: %q", r.phone.sent[0])
	}
}

func TestASecretInARememberedRuleIsNotSentInTheAnswer(t *testing.T) {
	r := newRig(t)
	p := blocked("d1")
	p.Remember = []string{"Allow `curl -H 'Authorization: Bearer " + aSecret + "'` in terminal", "Allow `ls` in terminal"}
	ch := r.raise(p)
	r.svc.Press(context.Background(), "tg", "cb1", "1", r.data(t, 2))
	<-ch
	edit := r.phone.edits["1"]
	if strings.Contains(edit, aSecret) || strings.Contains(edit, "sk-abc") {
		t.Errorf("the answer repeated a secret: %q", edit)
	}
	if !strings.Contains(edit, "Allow `ls` in terminal") {
		t.Errorf("the harmless rule is missing: %q", edit)
	}
}

// A second press of the same button (a double tap, or Telegram sending the update again) re-answers the press and leaves
// the message as the first press left it.
func TestASecondPressKeepsTheFirstAnswer(t *testing.T) {
	r := newRig(t)
	ch := r.raise(blocked("d1"))
	data := r.data(t, 0)
	r.svc.Press(context.Background(), "tg", "cb1", "1", data)
	<-ch
	first := r.phone.edits["1"]
	r.svc.Press(context.Background(), "tg", "cb2", "1", data)
	if r.phone.edits["1"] != first || !strings.Contains(first, "Approved") {
		t.Errorf("message = %q after a second press, want %q kept", r.phone.edits["1"], first)
	}
	if got := r.phone.answers[1]; !strings.Contains(got, "Already answered") {
		t.Errorf("second answer = %q, want it to say it was answered", got)
	}
}

// The same holds when the wait ended elsewhere first.
func TestAPressAfterTheWaitEndedElsewhereKeepsThatText(t *testing.T) {
	r := newRig(t)
	r.raise(blocked("d1"))
	data := r.data(t, 0)
	r.svc.Handle(assistant.AgentEvent{Type: assistant.EventGuardrailInvalidated, Payload: assistant.GuardrailInvalidatedPayload{DecisionID: "d1", Reason: "timeout"}})
	r.svc.Press(context.Background(), "tg", "cb1", "1", data)
	if !strings.Contains(r.phone.edits["1"], "Timed out") {
		t.Errorf("message = %q, want the timeout text kept", r.phone.edits["1"])
	}
}

// A block whose payload has no workspace takes it from the bus event.
func TestObserveFillsInTheWorkspaceFromTheBus(t *testing.T) {
	r := newRig(t)
	p := blocked("d1")
	p.WorkspaceID = ""
	r.svc.Observe("ws", assistant.AgentEvent{Type: assistant.EventGuardrailBlocked, Payload: p})
	ev := <-r.svc.queue
	r.svc.Handle(ev)
	if len(r.phone.sent) != 1 {
		t.Errorf("sent %d messages, want 1 (workspace taken from the bus)", len(r.phone.sent))
	}
}

// With the agent's own callback: the press makes it return allow, and the invalidation it publishes (which clears the web
// prompt) leaves the phone's answer in place.
func TestWithTheAgentsOwnApprovalWait(t *testing.T) {
	r := newRig(t)
	bus := eventbus.NewBus()
	defer bus.Stop()
	bus.AddTap(r.svc.Observe)
	events, _ := bus.Subscribe("ws", assistant.ChannelAssistant)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.svc.Run(ctx)

	wait := assistant.NewGuardrailDecisionCallback(r.store, func(ev assistant.AgentEvent) { bus.Publish("ws", ev) }, assistant.ChannelAssistant)
	type result struct {
		d   assistant.GuardrailDecision
		err error
	}
	got := make(chan result, 1)
	go func() {
		d, err := wait(ctx, blocked("d1"))
		got <- result{d, err}
	}()
	waitFor(t, func() bool { return r.svc.pendingCount() == 1 })

	r.svc.Press(context.Background(), "tg", "cb1", "1", r.data(t, 0))
	select {
	case res := <-got:
		if res.err != nil || !res.d.Allow {
			t.Fatalf("the agent's wait returned %+v, %v; want allow", res.d, res.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the agent's wait never returned")
	}
	invalidated := false
	deadline := time.After(2 * time.Second)
	for !invalidated {
		select {
		case ev := <-events:
			if p, ok := ev.Payload.(assistant.GuardrailInvalidatedPayload); ok && ev.Type == assistant.EventGuardrailInvalidated && p.DecisionID == "d1" {
				invalidated = true
			}
		case <-deadline:
			t.Fatal("the web prompt was never invalidated")
		}
	}
	time.Sleep(50 * time.Millisecond)
	if !strings.Contains(r.phone.edits["1"], "Approved") {
		t.Errorf("message = %q, want the phone's answer kept", r.phone.edits["1"])
	}
}

// Approvals go to a private chat only: a group's members would all read the tool and the request, and owner_user_id only limits who can press.
func TestAGroupConnectorIsNeverAsked(t *testing.T) {
	r := newRig(t)
	cfg := r.cfg["tg"]
	cfg.Settings = map[string]string{"workspace_id": "ws", "chat_id": "-100123", "owner_user_id": "7", "remote_approvals": "on"}
	r.cfg["tg"] = cfg
	r.raise(blocked("d1"))
	r.raise(blocked("d2"))
	if len(r.phone.sent) != 0 {
		t.Errorf("a group was sent %d approval questions: %v", len(r.phone.sent), r.phone.sent)
	}
	if len(r.svc.warnedGroup) != 1 {
		t.Errorf("the group connector was reported %d times, want once", len(r.svc.warnedGroup))
	}
}

// A press after the wait timed out says so, instead of "Already answered".
func TestAPressAfterATimeoutSaysItTimedOut(t *testing.T) {
	r := newRig(t)
	r.raise(blocked("d1"))
	data := r.data(t, 0)
	r.svc.Handle(assistant.AgentEvent{Type: assistant.EventGuardrailInvalidated, Payload: assistant.GuardrailInvalidatedPayload{DecisionID: "d1", Reason: "timeout"}})
	r.svc.Press(context.Background(), "tg", "cb1", "1", data)
	if got := r.phone.answers[len(r.phone.answers)-1]; got != "Timed out" {
		t.Errorf("the press after a timeout was answered %q, want Timed out", got)
	}
}
