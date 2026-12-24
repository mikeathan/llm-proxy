// draft_outcome.go — what a run's drafting tools really left the owner. A model whose drafts were all refused still ends on "I've created your panel, it is on
// your dashboard" (conv_20261223201436), so whether a card was made is read from the tools' results, never from what the model says (ADR-0177).
package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"maps"
	"slices"
	"strings"
	"sync"

	stacksdk "llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// draftOutcome is whether this run tried to draft something and whether a card came of it. A turn's calls may run side by side, so it is guarded.
type draftOutcome struct {
	mu   sync.Mutex
	tool string // the last drafting tool that made no card
	made bool
	// panel says that the card is of a panel or a board, which the owner looks for on the dashboard.
	panel bool
	// cards is how many of those there were: the second one is a change of the first, or another panel.
	cards  int
	nudged bool
	// tried says the model itself called a drafting tool, and not only the code.
	tried bool
	// failed counts the refused drafts of a panel or a board; an answer to read first is no refusal.
	failed int
	// blocked says the model called a drafting tool that this run no longer lets it call.
	blocked bool
	// changes says a draft was to replace a saved panel, which no new panel can stand for.
	changes bool
	// finished says the code has made its own try (finishDraft).
	finished bool
	// reply is what a drafting tool wants the owner told or asked instead of a draft.
	reply *stacksdk.DraftReply
	// seen is the answers that the other tools gave, and idle how many of their calls in a row failed or gave an answer that was there already.
	seen map[uint64]bool
	idle int
	// aside is how many calls in a row went to the files, the terminal or the memory, which no panel can show.
	aside int
	// told is the calls that told the model something new, latest last.
	told []stacksdk.SeenCall
}

func (d *draftOutcome) reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.tool, d.tried, d.made, d.panel, d.nudged, d.failed, d.changes, d.finished, d.reply, d.seen, d.idle, d.aside, d.told, d.blocked, d.cards = "", false, false, false, false, 0, false, false, nil, nil, 0, 0, nil, false, 0
}

// note reads one finished call. A drafting tool that answers without a card (a refusal, or an answer to read first) has drafted nothing.
func (d *draftOutcome) note(tc proxy.ToolCall, result any, err error) {
	call := tc.Function
	if !toolpolicy.Drafts(call.Name) {
		d.noteRead(tc, result, err)
		return
	}
	card, ok := result.(models.ToolCardResult)
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case ok && err == nil && card.Kind == stacksdk.DraftReplyCard:
		d.tool, d.reply = call.Name, draftReplyOf(card)
	case ok && err == nil:
		d.made = true
		if isPanelTool(call.Name) && card.Kind != stacksdk.DraftScriptCard {
			d.panel = true
			d.cards++
		}
	default:
		d.noteNoCard(tc.ID, call, err)
	}
}

// noteRead counts the calls in a row that told the model nothing new: a failure, or an answer that was there already but for the words that were asked with
// ("no device kitchen", "no device hall"). Each is a new call, so no guard against repeated calls sees such a tour. Something new starts the count again.
func (d *draftOutcome) noteRead(tc proxy.ToolCall, result any, err error) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(withoutAsked(fmt.Sprint(result), tc.Function.Arguments))) // a hash takes every write
	d.mu.Lock()
	defer d.mu.Unlock()
	if err == nil && !nothingForPanels(tc.Function.Name) {
		d.aside = 0
	}
	if err != nil || d.seen[h.Sum64()] {
		d.idle++
		return
	}
	if d.seen == nil {
		d.seen = map[uint64]bool{}
	}
	d.seen[h.Sum64()], d.idle = true, 0
	if args := json.RawMessage(tc.Function.Arguments); json.Valid(args) {
		d.tell(stacksdk.SeenCall{Tool: tc.Function.Name, Args: args})
	}
}

// tell keeps calls for the panel the code makes, latest last and each once. The caller holds the lock.
func (d *draftOutcome) tell(calls ...stacksdk.SeenCall) {
	for _, c := range calls {
		d.told = slices.DeleteFunc(d.told, func(had stacksdk.SeenCall) bool { return had.Tool == c.Tool && string(had.Args) == string(c.Args) })
		d.told = append(d.told, c)
	}
	d.told = d.told[max(0, len(d.told)-maxToldCalls):]
}

// callsInDraft is the calls that a refused draft was made of: a model that knew the right one and wrote the rest wrong has still named it. The stack reads each again
// before it takes one, as it does with a call the model made.
func callsInDraft(args string) (calls []stacksdk.SeenCall) {
	var draft struct {
		stacksdk.SeenCall
		Pieces []stacksdk.SeenCall `json:"pieces"`
		Calls  []stacksdk.SeenCall `json:"calls"`
	}
	if json.Unmarshal([]byte(args), &draft) != nil {
		return nil
	}
	for _, c := range slices.Concat(draft.Calls, draft.Pieces, []stacksdk.SeenCall{draft.SeenCall}) {
		if c.Tool != "" && len(c.Args) > 0 {
			calls = append(calls, c)
		}
	}
	return calls
}

// maxToldCalls bounds the calls handed on for the panel the code makes.
const maxToldCalls = 8

func (d *draftOutcome) toldCalls() []stacksdk.SeenCall {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.told)
}

// withoutAsked is an answer without the texts of the arguments it answers, so that two answers that only repeat their question are one.
func withoutAsked(answer, args string) string {
	var given map[string]any
	if json.Unmarshal([]byte(args), &given) != nil {
		return answer
	}
	for _, key := range slices.Sorted(maps.Keys(given)) {
		if text, ok := given[key].(string); ok && strings.TrimSpace(text) != "" {
			answer = strings.ReplaceAll(answer, text, "·")
		}
	}
	return answer
}

// nothingForPanels says whether a tool of ours reads what no panel can. Asked for the size of a library that no source has, LFM2.5 24B looked for it with ten such calls in
// seven minutes (2026-12-24), and each answer was new.
func nothingForPanels(tool string) bool {
	spec, ours := models.SpecOf(tool)
	return ours && slices.Contains([]string{models.CategoryFileSystem, models.CategoryTerminal, models.CategoryMemory}, spec.Category)
}

// noteTry counts a call that no panel comes of, before it runs: one that the guardrails refuse is a try too.
func (d *draftOutcome) noteTry(tool string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if nothingForPanels(tool) {
		d.aside++
	}
}

func (d *draftOutcome) asideReads() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.aside
}

func (d *draftOutcome) idleReads() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.idle
}

// noteNoCard counts a refused draft of a panel or a board, and remembers one that was to replace a saved panel. The caller holds the lock.
func (d *draftOutcome) noteNoCard(callID string, call proxy.FunctionCall, err error) {
	d.tool = call.Name
	if !strings.HasPrefix(callID, ownCallPrefix) {
		d.tried = true
		d.tell(callsInDraft(call.Arguments)...)
	}
	if !isPanelTool(call.Name) {
		return
	}
	if err != nil && !errors.Is(err, models.ErrCorrectiveRefusal) {
		d.failed++
	}
	var args struct {
		Replaces string `json:"replaces"`
	}
	d.changes = d.changes || json.Unmarshal([]byte(call.Arguments), &args) == nil && strings.TrimSpace(args.Replaces) != ""
}

// noteBlocked says that the model went on with a drafting tool it may not call any more: it called one ten times over (LFM2.5 24B, 2026-12-23), the right draft among them.
func (d *draftOutcome) noteBlocked(tool string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.blocked = d.blocked || isPanelTool(tool)
}

func (d *draftOutcome) isBlocked() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.blocked
}

func isPanelTool(name string) bool {
	return name == stacksdk.ProposePanelTool || name == stacksdk.ProposeBoardTool
}

func (d *draftOutcome) hasCard() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.made
}

// madePanel says whether the owner has a card of a panel or a board.
func (d *draftOutcome) madePanel() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.panel
}

// panelCards is how many cards of a panel or a board the run has made.
func (d *draftOutcome) panelCards() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cards
}

// draftReplyOf is what the card says the owner is to be told, or nil where it says nothing.
func draftReplyOf(card models.ToolCardResult) *stacksdk.DraftReply {
	var reply stacksdk.DraftReply
	if json.Unmarshal(card.Data, &reply) != nil || strings.TrimSpace(reply.Text) == "" {
		return nil
	}
	return &reply
}

func (d *draftOutcome) modelTried() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.tried
}

// unfinished is the last drafting tool that made no card, "" when none was called. open is false once there is a card.
func (d *draftOutcome) unfinished() (tool string, open bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.tool, !d.made
}

// changesSaved says a draft named a saved panel to replace. A small model fills that in for a new panel too, so it is weighed with the owner's words.
func (d *draftOutcome) changesSaved() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.changes
}

func (d *draftOutcome) failures() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.failed
}

// finishOnce is true the first time it is asked.
func (d *draftOutcome) finishOnce() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	first := !d.finished
	d.finished = true
	return first
}

// takeReply is what the owner is to be told or asked, once.
func (d *draftOutcome) takeReply() *stacksdk.DraftReply {
	d.mu.Lock()
	defer d.mu.Unlock()
	reply := d.reply
	d.reply = nil
	return reply
}

// missing is the drafting tool of a run that tried and made no card at all, or "".
func (d *draftOutcome) missing() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.made {
		return ""
	}
	return d.tool
}

// nudgeOnce is true the first time it is asked.
func (d *draftOutcome) nudgeOnce() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	first := !d.nudged
	d.nudged = true
	return first
}

// nudgeMissingDraft keeps an answer that would end a run with nothing drafted from being the last word, once: the model is told that no card was made and may
// make the call or say so. A tool the run has stopped cannot be called again, so then there is nothing to ask for.
func (s *runSession) nudgeMissingDraft(turnMsg proxy.Message) bool {
	a := s.agent
	tool := a.drafts.missing()
	if tool == "" || !a.drafts.modelTried() && !s.wantsPanel() || !a.attendedWebChat(s.ctx) || a.toolFailure.stopped(tool) || !a.drafts.nudgeOnce() {
		return false
	}
	a.deps.Logger.Warn("the run would end with nothing drafted, nudging", "tool", tool)
	s.history = append(s.history, turnMsg)
	a.notify(EventMessage, turnMsg)
	s.history = append(s.history, proxy.Message{Role: proxy.UserRole, Content: prompts.NothingDraftedNudge(tool)})
	return true
}

// savesDraftAsFact says whether a call would keep a panel of this run as a fact in memory. A small model does so in half of its panel chats although the card's note
// says that there is nothing to save, and later chats then read of a panel that nobody added. An owner who asks for it to be remembered gets it remembered.
func (a *Agent) savesDraftAsFact(tc proxy.ToolCall) bool {
	if tc.Function.Name != models.ToolMemoryUpdate || !a.drafts.madePanel() || a.runS != nil && asksToRemember(a.runS.request+" "+strings.Join(a.runS.answers, " ")) {
		return false
	}
	text := strings.ToLower(tc.Function.Arguments)
	return strings.Contains(text, "panel") || strings.Contains(text, "dashboard")
}

func asksToRemember(message string) bool {
	message = strings.ToLower(message)
	return slices.ContainsFunc([]string{"remember", "memory", "memorise", "memorize", "don't forget", "note that", "keep in mind"}, func(w string) bool { return strings.Contains(message, w) })
}

// withDraftNotice is the run's last answer with our own line under it: that nothing was drafted, so the owner is never left to look for a card there is not, or
// that a panel is on its card and not on the dashboard, which a model says wrong about one time in five.
func (a *Agent) withDraftNotice(ctx context.Context, answer string) string {
	if !a.attendedWebChat(ctx) {
		return answer
	}
	if a.drafts.madePanel() {
		return answer + prompts.PanelOnCardNotice
	}
	tool := a.drafts.missing()
	if tool == "" {
		return answer
	}
	a.deps.Logger.Warn("the run ended with nothing drafted", "tool", tool)
	return answer + prompts.NothingDraftedNotice(tool)
}
