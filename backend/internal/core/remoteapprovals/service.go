// Package remoteapprovals asks the owner, on their phone, about a tool call a guardrail blocked, and applies the answer.
//
// A blocked call is one the agent is waiting on (assistant.GuardrailDecisionStore). The web UI answers it through its own
// prompt; this service sends the same question to an opted-in connector as a message with buttons and resolves the very
// same wait when one is pressed, through assistant.ResolveGuardrailDecision, so whichever answers first wins and the other
// surface is updated to say so.
package remoteapprovals

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/assistant/guardrails"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

const (
	// SettingRemoteApprovals is the connector setting that opts a connector in: "on" sends it every blocked tool call of
	// its workspace. Off (absent) by default, because it is a new outbound message for every block.
	SettingRemoteApprovals = "remote_approvals"

	// maxPending bounds the sent-buttons table: the oldest are forgotten and then answer as stale.
	maxPending = 100
	// maxAnswered bounds the record of answered tokens.
	maxAnswered = 200
	// queueSize bounds the events waiting for the worker; a full queue drops the event (the web prompt still shows).
	queueSize = 64

	maxArgsShown   = 200
	maxReasonShown = 300
	sendTimeout    = 15 * time.Second

	callbackPrefix = "g:"
	codeApprove    = "a"
	codeDeny       = "d"
	codeAlways     = "p"

	staleText = "No longer waiting: the question was answered, has timed out, or the service restarted."
)

// Deps is what the service needs; everything is a narrow read.
type Deps struct {
	// Connectors finds a connector by name; one with buttons implements tools.InteractiveSender.
	Connectors interface {
		GetByName(name string) (tools.Connector, bool)
	}
	// Config returns the connectors as configured now (read on every event, so a settings change applies at once).
	Config func() map[string]models.ConnectorConfig
	Store  *assistant.GuardrailDecisionStore
	// Engine returns the guardrail engine used to persist a late "allow and remember"; may be nil.
	Engine func() *guardrails.GuardrailEngine
	Logger logging.Logger
}

// Service sends blocked tool calls to the owner's phone and applies their answers.
type Service struct {
	deps  Deps
	queue chan assistant.AgentEvent

	mu      sync.Mutex
	pending map[string]*entry   // by token
	byID    map[string][]string // decision ID -> tokens
	order   []string            // tokens, oldest first

	// answered remembers the tokens of questions already answered (by a press here, or by the wait ending elsewhere), so a
	// second press of the same button, a double tap or Telegram sending the update again, answers "already answered" and
	// leaves the message as it is instead of marking it stale.
	answered      map[string]string // token -> how it ended: answered here, or the wait's end reason
	answeredOrder []string

	warnedGroup map[string]struct{} // connectors already reported as a group chat
}

// entry is one message with buttons that is waiting for an answer.
type entry struct {
	token, decisionID, connector, ref string
	remember                          []string
}

func New(d Deps) *Service {
	return &Service{deps: d, queue: make(chan assistant.AgentEvent, queueSize), pending: map[string]*entry{}, byID: map[string][]string{}, answered: map[string]string{}, warnedGroup: map[string]struct{}{}}
}

// Observe is the event bus tap: it hands a blocked or invalidated event to the worker and returns at once (it runs on the
// agent loop's goroutine). A full queue drops the event.
func (s *Service) Observe(workspaceID string, ev assistant.AgentEvent) {
	switch ev.Type {
	case assistant.EventGuardrailBlocked:
		p, ok := ev.Payload.(assistant.GuardrailBlockedPayload)
		if !ok {
			return
		}
		if p.WorkspaceID == "" {
			p.WorkspaceID = workspaceID // the bus knows it even when the payload does not
			ev.Payload = p
		}
	case assistant.EventGuardrailInvalidated:
		if _, ok := ev.Payload.(assistant.GuardrailInvalidatedPayload); !ok {
			return
		}
	default:
		return
	}
	select {
	case s.queue <- ev:
	default:
		s.deps.Logger.Warn("remote approvals: queue full, an approval was not sent to the phone")
	}
}

// Run handles queued events until ctx ends. Start it once, from the application's startup.
func (s *Service) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-s.queue:
			s.Handle(ev)
		}
	}
}

// Handle acts on one event: a block is sent to the opted-in connectors, an invalidation updates their messages.
func (s *Service) Handle(ev assistant.AgentEvent) {
	switch p := ev.Payload.(type) {
	case assistant.GuardrailBlockedPayload:
		s.sendBlocked(p)
	case assistant.GuardrailInvalidatedPayload:
		s.followEnd(p)
	}
}

// optedIn lists the connectors that should be asked about a block in workspace, in name order.
func (s *Service) optedIn(workspaceID string) []string {
	if workspaceID == "" {
		return nil
	}
	var names []string
	for name, cfg := range s.deps.Config() {
		st := cfg.Settings
		if cfg.Enabled && cfg.Type == models.ConnectorTypeTelegram && st[SettingRemoteApprovals] == "on" &&
			st["workspace_id"] == workspaceID && st["chat_id"] != "" {
			if models.IsGroupChatID(st["chat_id"]) {
				// owner_user_id limits who can press, not who can read: every member of a group would see the tool and the request.
				s.warnGroupOnce(name)
				continue
			}
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// warnGroupOnce says, once per connector, why a group connector is not asked.
func (s *Service) warnGroupOnce(name string) {
	s.mu.Lock()
	_, seen := s.warnedGroup[name]
	s.warnedGroup[name] = struct{}{}
	s.mu.Unlock()
	if !seen {
		s.deps.Logger.Warn("remote approvals: not sent, the connector's chat is a group; approvals go to a private chat only", "connector", name)
	}
}

func (s *Service) sendBlocked(p assistant.GuardrailBlockedPayload) {
	for _, name := range s.optedIn(p.WorkspaceID) {
		conn, ok := s.deps.Connectors.GetByName(name)
		if !ok {
			continue
		}
		phone, ok := conn.(tools.InteractiveSender)
		if !ok {
			continue
		}
		token, err := newToken()
		if err != nil {
			s.deps.Logger.Warn("remote approvals: no random token", "error", err)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		ref, err := phone.SendWithActions(ctx, approvalText(p), buttons(token, len(p.Remember) > 0))
		cancel()
		if err != nil {
			s.deps.Logger.Warn("remote approvals: could not send the question", "connector", name, "error", err)
			continue
		}
		s.add(&entry{token: token, decisionID: p.DecisionID, connector: name, ref: ref, remember: p.Remember})
	}
}

func buttons(token string, canRemember bool) []tools.Action {
	acts := []tools.Action{
		{Label: "Approve once", Data: callbackPrefix + token + ":" + codeApprove},
		{Label: "Deny", Data: callbackPrefix + token + ":" + codeDeny},
	}
	if canRemember {
		acts = append(acts, tools.Action{Label: "Always allow", Data: callbackPrefix + token + ":" + codeAlways})
	}
	return acts
}

// approvalText is the question. The tool, its category and the reason are shown; the arguments are cut short and left
// out when they look like they hold a secret, because they can hold commands, paths and tokens and the message goes to a
// third party.
func approvalText(p assistant.GuardrailBlockedPayload) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Approval needed\nTool: %s (%s)\n", p.Tool, p.Category)
	if reason := safeText(p.Reason, maxReasonShown); reason != "" {
		fmt.Fprintf(&b, "Why: %s\n", reason)
	}
	switch {
	case p.Args == "":
	case tools.ContainsSecret(p.Args):
		b.WriteString("Request: hidden here because it may hold a secret. Open the web UI to see it.\n")
	default:
		fmt.Fprintf(&b, "Request: %s\n", cut(p.Args, maxArgsShown))
	}
	return strings.TrimRight(b.String(), "\n")
}

// hiddenText stands where text that may hold a secret would be.
const hiddenText = "(hidden here: it may hold a secret)"

// safeText is s cut to limit characters, or hiddenText when it looks like it holds a secret. The reason and the remembered
// rules are built from the tool's arguments, so they can hold the same secret the request does.
func safeText(s string, limit int) string {
	if tools.ContainsSecret(s) {
		return hiddenText
	}
	return cut(s, limit)
}

// cut is s on one line, cut to limit characters. One line, because the reason and the request come from the model's own tool call:
// a newline inside could draw a fake "Tool:" or "Why:" line in the question the owner is about to approve.
func cut(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}

func newToken() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *Service) add(e *entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[e.token] = e
	s.byID[e.decisionID] = append(s.byID[e.decisionID], e.token)
	s.order = append(s.order, e.token)
	for len(s.order) > maxPending {
		s.dropLocked(s.order[0])
	}
}

// dropLocked forgets a token everywhere. The caller holds s.mu.
func (s *Service) dropLocked(token string) {
	e := s.pending[token]
	delete(s.pending, token)
	for i, t := range s.order {
		if t == token {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	if e == nil {
		return
	}
	ids := s.byID[e.decisionID]
	for i, t := range ids {
		if t == token {
			ids = append(ids[:i], ids[i+1:]...)
			break
		}
	}
	if len(ids) == 0 {
		delete(s.byID, e.decisionID)
	} else {
		s.byID[e.decisionID] = ids
	}
}

func (s *Service) pendingCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending)
}

// take removes and returns the entry for a token sent through connector (a button works once), or nil. alreadyAnswered reports that the token
// was answered before.
func (s *Service) take(token, connector string) (e *entry, how string, alreadyAnswered bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e = s.pending[token]; e != nil {
		if e.connector != connector {
			return nil, "", false // another connector's token: not this one's to answer, and not used up by trying
		}
		s.dropLocked(token)
		s.markAnsweredLocked(token, endPressed)
		return e, "", false
	}
	how, alreadyAnswered = s.answered[token]
	return nil, how, alreadyAnswered
}

// markAnsweredLocked records an answered token, forgetting the oldest beyond maxAnswered. The caller holds s.mu.
func (s *Service) markAnsweredLocked(token, how string) {
	if _, ok := s.answered[token]; ok {
		return
	}
	s.answered[token] = how
	s.answeredOrder = append(s.answeredOrder, token)
	for len(s.answeredOrder) > maxAnswered {
		delete(s.answered, s.answeredOrder[0])
		s.answeredOrder = s.answeredOrder[1:]
	}
}

// followEnd edits the messages of a wait that ended without a press here: answered in the web UI, timed out, or cancelled.
// A message already answered by a press is no longer pending, so it keeps the text the press gave it.
func (s *Service) followEnd(p assistant.GuardrailInvalidatedPayload) {
	s.mu.Lock()
	var entries []*entry
	for _, t := range append([]string(nil), s.byID[p.DecisionID]...) {
		entries = append(entries, s.pending[t])
		s.dropLocked(t)
		s.markAnsweredLocked(t, p.Reason)
	}
	s.mu.Unlock()
	text := endText(p.Reason)
	for _, e := range entries {
		s.edit(e.connector, e.ref, text)
	}
}

// endPressed is the record of a question answered by a press here; any other value is the reason the wait ended.
const endPressed = "pressed"

// alreadyText is the toast for a press on a question that was answered before: it says how it ended.
func alreadyText(how string) string {
	switch how {
	case "timeout":
		return "Timed out"
	case "decision_resolved":
		return "Answered elsewhere"
	case "context_cancelled":
		return "The run was cancelled"
	}
	return "Already answered"
}

func endText(reason string) string {
	switch reason {
	case "decision_resolved":
		return "Answered elsewhere, for example in the web UI."
	case "timeout":
		return "Timed out, so the tool call was skipped."
	case "context_cancelled":
		return "The run was cancelled."
	}
	return "No longer waiting."
}

// Press applies a button press from the owner (the webhook has already checked the sender). It answers the press, resolves
// the wait and edits the message to say what happened. messageRef is the message the button was on, used to clear the
// buttons of a question this service no longer knows (after a restart).
func (s *Service) Press(ctx context.Context, connector, callbackID, messageRef, data string) {
	token, code, ok := parseData(data)
	if !ok {
		s.answer(ctx, connector, callbackID, "Unknown button") // stops the spinner on the phone
		return
	}
	e, how, already := s.take(token, connector)
	if already {
		// A repeat of a press already applied: the message keeps what that press (or the end of the wait) wrote on it.
		s.answer(ctx, connector, callbackID, alreadyText(how))
		return
	}
	if e == nil {
		s.answer(ctx, connector, callbackID, "No longer waiting")
		s.edit(connector, messageRef, staleText)
		return
	}
	decision := assistant.GuardrailDecision{Allow: code != codeDeny, Persist: code == codeAlways}
	var engine *guardrails.GuardrailEngine
	if s.deps.Engine != nil {
		engine = s.deps.Engine()
	}
	outcome, err := assistant.ResolveGuardrailDecision(s.deps.Store, engine, e.decisionID, decision)
	toast, text := outcomeText(code, outcome, err, e.remember)
	s.answer(ctx, connector, callbackID, toast)
	s.edit(connector, e.ref, text)
}

func parseData(data string) (token, code string, ok bool) {
	rest, found := strings.CutPrefix(data, callbackPrefix)
	if !found {
		return "", "", false
	}
	token, code, found = strings.Cut(rest, ":")
	if !found || token == "" || (code != codeApprove && code != codeDeny && code != codeAlways) {
		return "", "", false
	}
	return token, code, true
}

func outcomeText(code string, outcome assistant.GuardrailOutcome, err error, remember []string) (toast, text string) {
	if err != nil {
		return "Could not save", "Could not save that rule, so nothing was remembered. Use the web UI."
	}
	switch outcome {
	case assistant.GuardrailNotFound:
		return "No longer waiting", staleText
	case assistant.GuardrailLatePersisted:
		return "Remembered", "The question had timed out, so that call stays skipped, but this is remembered for next time:\n" +
			rememberLines(remember) + "\nUndo it in Settings → Agent Guardrails."
	}
	switch code {
	case codeDeny:
		return "Denied", "Denied ✗"
	case codeAlways:
		return "Always allowed", "Always allowed ✓\n" + rememberLines(remember) + "\nUndo it in Settings → Agent Guardrails."
	}
	return "Approved", "Approved once ✓"
}

// maxRememberShown bounds how many remembered rules an answer repeats.
const maxRememberShown = 5

func rememberLines(lines []string) string {
	if len(lines) == 0 {
		return "(nothing new)"
	}
	shown := make([]string, 0, maxRememberShown)
	for _, l := range lines[:min(len(lines), maxRememberShown)] {
		shown = append(shown, safeText(l, maxReasonShown))
	}
	out := "• " + strings.Join(shown, "\n• ")
	if more := len(lines) - len(shown); more > 0 {
		out += fmt.Sprintf("\n…and %d more", more)
	}
	return out
}

// answer acknowledges a press and edit rewrites a message; both are best effort and logged, never fatal.
func (s *Service) answer(ctx context.Context, connector, callbackID, text string) {
	phone := s.phone(connector)
	if phone == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if err := phone.AnswerCallback(ctx, callbackID, text); err != nil {
		s.deps.Logger.Warn("remote approvals: could not answer the press", "connector", connector, "error", err)
	}
}

func (s *Service) edit(connector, ref, text string) {
	phone := s.phone(connector)
	if phone == nil || ref == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	if err := phone.UpdateMessage(ctx, ref, text); err != nil {
		s.deps.Logger.Warn("remote approvals: could not update the message", "connector", connector, "error", err)
	}
}

func (s *Service) phone(connector string) tools.InteractiveSender {
	conn, ok := s.deps.Connectors.GetByName(connector)
	if !ok {
		return nil
	}
	phone, _ := conn.(tools.InteractiveSender)
	return phone
}
