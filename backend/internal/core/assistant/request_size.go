package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"llm-proxy/internal/core/assistant/reasoning"
	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/assistant/usage"
	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// shrinkFloorChars is the least a message is cut to when a history is made to fit, so every kept result stays readable.
const shrinkFloorChars = 256

// newestResultReserveChars is the least the newest tool result keeps when a history is made to fit: the result the model is about to read, which a
// floor of 256 left as two fragments (conv_20261221124521: the refusal it had to act on was cut to its first and last 128 characters). Older
// results, the head and every other message still give down to the floor. A history that cannot fit with this reserve is reported as not fitting
// (shrinkHistory's second result), and a chat that may stub schemas then refuses the turn (blindTurn) instead of going on blind.
const newestResultReserveChars = 4000

// requestSize is one prepared request measured against what the model may take, in characters.
type requestSize struct {
	chars   int // what limit is stated on: the messages and, for a local native-tools request, the tool schemas
	history int // the conversation's own messages, before the prompt is enriched
	limit   int // what the request may carry; 0 means no limit is known
	full    int // the whole request on any provider: its messages and its tool schemas
	held    int // the part of a cloud history allowance that the model's published window has no room for; 0 on every other run
}

func (s requestSize) over() bool { return s.limit > 0 && s.chars+s.held > s.limit }

// overhead is what the limit must cover beyond the conversation: the system prompt's additions, the tool schemas and what a cloud window holds back.
func (s requestSize) overhead() int { return max(s.chars-s.history, 0) + s.held }

func (a *Agent) isLocalWorkload() bool { return a.config.WorkloadClass == models.WorkloadLocal }

// fitToolsToWindow shows a chat on a small local window the everyday core tools only: every tool's description and
// schema fill an 8192-token window before the question is read. A run that named its own tools (an allow list) keeps
// them, and an automation is never trimmed: nobody is there to see that a tool its task needs was left out, so it
// fails with the too-large error instead of reporting without that tool. Decided once, when the run is built, so the
// tool list stays the same every turn.
func (a *Agent) fitToolsToWindow(allowed []string) {
	if len(allowed) > 0 || a.config.Channel != ChannelAssistant || !toolpolicy.IsSmallWindow(a.config.WorkloadClass, a.config.ContextBudget) {
		return
	}
	a.deps.Provider = toolpolicy.SmallWindowTools(a.deps.Provider)
	a.smallWindow = true
	a.deps.Logger.Warn("small context window: this run is offered the core tools only",
		"model", a.config.ModelName, "context_budget", a.config.ContextBudget, "kept_categories", toolpolicy.SmallWindowCategories)
}

// requestLimit is the characters a request may carry. On a local model ContextBudget is derived from the serving window
// (window minus the output reserve, at 4 characters a token), so it is scaled by what the model's tokens really cost:
// dense tool output (JSON, HTML) costs more tokens per character than prose, and the nominal figure let a 16k window
// overflow. On a cloud model ContextBudget is a history allowance chosen for cost, not a window, and is used as given.
func (a *Agent) requestLimit() int {
	budget := a.config.ContextBudget
	if budget <= 0 || !a.isLocalWorkload() {
		return max(budget, 0)
	}
	return int(math.Round(float64(budget) * a.tokenRatios().CharsPerToken(a.config.ModelName) / orchestrator.LocalCharsPerToken))
}

// stubLimit is the request limit the decision to stub tool schemas measures against: the same as requestLimit, at the ratio the model has measured
// (kept across restarts), read down to a step and frozen for the chat on its first read (orchestrator.TokenRatios.StubRatio). The learned ratio moves
// with every reply, so a decision on it could flip between two messages of one chat, change the tools field and make the model server read the whole
// prompt again (44 s for 14k tokens on vertex); frozen, the set depends on the tool list, the head, the job and the chat alone. A model never measured
// is judged at the default, which errs towards pruning. The sieve and the output room keep the live ratio, where a real measurement is the point.
//
// It is what the window leaves after the output cap on every provider: a cloud model's budget is a cost allowance, so there it is read from the
// published window, and is 0 when none is known.
func (a *Agent) stubLimit() int {
	room := a.promptRoomTokens()
	if room <= 0 {
		return 0
	}
	return int(math.Round(room * a.tokenRatios().StubRatio(a.config.ConversationID, a.config.ModelName)))
}

// promptRoomTokens is the tokens a prompt may take: the window less the output cap. 0 when the run's window is not known.
func (a *Agent) promptRoomTokens() float64 {
	if a.isLocalWorkload() {
		return float64(max(a.config.ContextBudget, 0)) / orchestrator.LocalCharsPerToken
	}
	return float64(max(a.config.WindowTokens-a.config.MaxTokens, 0))
}

// tokenRatios is the store of measured ratios; nil (a valid store that knows nothing) without an orchestrator.
func (a *Agent) tokenRatios() *orchestrator.TokenRatios {
	if a.deps.Orchestrator == nil {
		return nil
	}
	return a.deps.Orchestrator.Ratios
}

// heldByWindow is how much of a cloud run's history allowance its published window has no room for once the tools are counted. The allowance is stated on
// the messages alone, so on a small window (16k, 32k) it could promise the history room the tool schemas already take. 0 on a local run, whose limit is
// the window already, and when no window is known.
func (a *Agent) heldByWindow(allowance, tools int) int {
	room := a.promptRoomTokens()
	if a.isLocalWorkload() || room <= 0 {
		return 0
	}
	return max(allowance-int(room*a.tokenRatios().CharsPerToken(a.config.ModelName))+tools, 0)
}

// measureRequest sizes the request a turn would send for history: the prepared messages plus, when the model takes its
// tools natively, their schemas, which travel in the tools field and are rendered into the prompt by the server. A cloud
// request is measured by its messages alone, the basis its allowance is stated on; its whole size is in full, and what its
// window cannot give of the allowance in held.
func (a *Agent) measureRequest(history []proxy.Message, tools []proxy.Tool) requestSize {
	if a.config.ContextBudget <= 0 {
		return requestSize{}
	}
	llmTools := a.wireTools(tools)
	if !a.config.UseNativeTools {
		llmTools = nil
	}
	prepared, _ := a.prepareMessagesForTurn(history, tools, llmTools)
	size := requestSize{chars: historyMessagesChars(prepared), history: historyMessagesChars(history), limit: a.requestLimit()}
	schemas := toolSchemaChars(llmTools)
	size.full = size.chars + schemas
	if a.isLocalWorkload() {
		size.chars = size.full
	}
	size.held = a.heldByWindow(size.limit, schemas)
	return size
}

// sentRequestChars is the size of a request as measured for learning its token ratio: everything the server counts.
func sentRequestChars(req proxy.ChatRequest) int {
	return historyMessagesChars(req.Messages) + toolSchemaChars(req.Tools)
}

func historyMessagesChars(messages []proxy.Message) int {
	total := 0
	for _, m := range messages {
		total += messageChars(m)
	}
	return total
}

// toolSchemaChars is the size of the tool definitions a native-tools request carries in its tools field (about 6 KB
// for the twelve built-in tools).
func toolSchemaChars(tools []proxy.Tool) int {
	if len(tools) == 0 {
		return 0
	}
	b, err := json.Marshal(tools)
	if err != nil {
		return 0
	}
	return len(b)
}

// sendStream and sendChat are the one place a request leaves the agent: the request's size is noted on the way out
// so the server's count of it can be matched to it when it comes back.
func (a *Agent) sendStream(ctx context.Context, req proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
	req.Messages = replayableMessages(req.Messages)
	a.noteSent(req)
	return a.deps.Client.Stream(ctx, req)
}

func (a *Agent) sendChat(ctx context.Context, req proxy.ChatRequest) (*proxy.ChatResponse, error) {
	req.Messages = replayableMessages(req.Messages)
	a.noteSent(req)
	return a.deps.Client.Chat(ctx, req)
}

func (a *Agent) noteSent(req proxy.ChatRequest) {
	a.sentNewChat.Store(startsChat(req.Messages))
	a.sentAt.Store(time.Now().UnixNano())
	a.sentChars.Store(int64(sentRequestChars(req)))
}

// sentTime is when the last request left; the zero time when none did.
func (a *Agent) sentTime() time.Time {
	if at := a.sentAt.Load(); at > 0 {
		return time.Unix(0, at)
	}
	return time.Time{}
}

// sinceSent is how long ago the last request left; 0 when none did.
func (a *Agent) sinceSent() time.Duration {
	if at := a.sentAt.Load(); at > 0 {
		return time.Since(time.Unix(0, at))
	}
	return 0
}

// startsChat reports whether a request is the first call of a chat: no assistant or tool message precedes the model's
// turn, so everything before the first question is the stable head the prompt cache should already hold.
func startsChat(messages []proxy.Message) bool {
	for _, m := range messages {
		if m.Role == proxy.AssistantRole || m.Role == proxy.ToolRole {
			return false
		}
	}
	return true
}

// reusedPercent is the share of a call's prompt the server took from its cache, rounded down; 0 when none was reported.
func reusedPercent(u *proxy.TokenUsage) int {
	if u.PromptTokens <= 0 || u.CachedTokens <= 0 {
		return 0
	}
	return min(u.CachedTokens*100/u.PromptTokens, 100)
}

// recordUsage adds a call's reported tokens to the run's tracker and learns the model's token ratio from them.
func (a *Agent) recordUsage(ctx context.Context, usage *proxy.TokenUsage) {
	a.recordUsageTimed(ctx, usage, 0)
}

// recordUsageTimed is recordUsage for a streamed call, with the time its first token took to arrive (0 when it did not
// stream or sent none). The line also carries the call's whole duration, so a slow cloud model reads from the same line.
func (a *Agent) recordUsageTimed(ctx context.Context, reported *proxy.TokenUsage, firstByte time.Duration) {
	recordReportedUsage(ctx, reported)
	if t := usage.FromContext(ctx); t != nil {
		t.AddFirstByte(firstByte)
	}
	if reported != nil {
		// One line per call: a history rewrite shows as cached collapsing to ~0 on the call after it, and a new chat
		// (new_chat true) that reuses little of its prompt shows the stable head broke.
		a.deps.Logger.Info("llm call usage", "model", a.config.ModelName, "prompt_tokens", reported.PromptTokens,
			"cached_tokens", reported.CachedTokens, "completion_tokens", reported.CompletionTokens,
			"uncached_tokens", max(reported.PromptTokens-reported.CachedTokens, 0),
			"reused_pct", reusedPercent(reported), "new_chat", a.sentNewChat.Load(),
			"ttfb_ms", firstByte.Milliseconds(), "call_ms", a.sinceSent().Milliseconds())
	}
	if reported == nil && firstByte > 0 {
		// A provider that reports no tokens still has a wait worth reading.
		a.deps.Logger.Info("llm call timing", "model", a.config.ModelName,
			"ttfb_ms", firstByte.Milliseconds(), "call_ms", a.sinceSent().Milliseconds())
	}
	a.learnTokenRatio(int(a.sentChars.Load()), reported)
}

// learnTokenRatio teaches the orchestrator how many characters of this model's requests cost one token, from the
// server's own count of a request of sentChars characters. Only a model whose window is known is measured: nothing else reads the ratio.
func (a *Agent) learnTokenRatio(sentChars int, usage *proxy.TokenUsage) {
	if usage == nil || a.deps.Orchestrator == nil || (!a.isLocalWorkload() && a.config.WindowTokens <= 0) {
		return
	}
	a.deps.Orchestrator.Ratios.Observe(a.config.ModelName, sentChars, usage.PromptTokens)
}

// shrinkHistory cuts a history down to target characters and reports whether it fits. It cuts the messages after the
// locked head oldest first, then the head's own messages (a long paste in the first question, a long first answer:
// nothing else bounds them, and the stored conversation keeps them whole), then the newest message, which the model
// is about to read, and last the question being worked on (taskIndex), unless it is still in the head. The system
// prompt and the sieve's own note, ledger and warning are never cut, and nothing is dropped. Messages are cut to a floor, head and tail around a
// marker; tool-call arguments count towards the size but are never cut, so they stay valid JSON. The caller's slice is
// not modified.
func shrinkHistory(history []proxy.Message, target int) ([]proxy.Message, bool) {
	total := historyMessagesChars(history)
	if total <= target {
		return history, true
	}
	out := slices.Clone(history)
	for _, i := range cutOrder(len(out), taskIndex(out)) {
		if total <= target {
			break
		}
		if out[i].Role != proxy.SystemRole && !isSieveMessage(out[i]) {
			floor := shrinkFloorChars
			if i == len(out)-1 && out[i].Role == proxy.ToolRole {
				floor = newestResultReserveChars
			}
			total -= cutMessage(&out[i], total-target, floor)
		}
	}
	return out, total <= target
}

// cutOrder is the order shrinkHistory cuts a history of n messages in: after the locked head oldest first, then the
// head, then the newest, and last the question being worked on (task, -1 when none). A question still in the head is
// never cut: when it alone is too big the run says so (ErrPromptTooLarge) instead of answering a shortened one.
func cutOrder(n, task int) []int {
	order := make([]int, 0, n)
	add := func(i int) {
		if i != task {
			order = append(order, i)
		}
	}
	for i := sieveLockedHead; i < n-1; i++ {
		add(i)
	}
	for i := 0; i < min(sieveLockedHead, n-1); i++ {
		add(i)
	}
	if n > 0 {
		add(n - 1)
	}
	if task >= sieveLockedHead && task < n {
		order = append(order, task)
	}
	return order
}

// cutMessage removes about want characters from a message's content, then its reasoning, never below the floor (the reserve, for the newest tool
// result), and returns how many it removed.
func cutMessage(m *proxy.Message, want, floor int) int {
	before := messageChars(*m)
	m.Content = cutText(m.Content, want, floor)
	if removed := before - messageChars(*m); removed < want {
		m.ReasoningContent = cutText(m.ReasoningContent, want-removed, shrinkFloorChars)
	}
	return before - messageChars(*m)
}

// cutText shortens s by about want characters, counting the marker that replaces the middle, and leaves it alone when
// that would take it below the floor or gain nothing.
func cutText(s string, want, floor int) string {
	limit := max(len(s)-want-len(sieveTruncationMarker), floor)
	if limit+len(sieveTruncationMarker) >= len(s) {
		return s
	}
	return truncateLongContent(s, limit)
}

// shrinkToReportedWindow answers a typed overflow rejection, from a local server or a cloud provider. The server said how many tokens the request
// was and how many its window holds, and the agent knows how many characters it sent, so the target is exact: the sent
// size scaled to the window less the output reserve, less what the request carries beyond the conversation. The
// rejection also teaches the model's token ratio. handled is false when the rejection carries no counts, and the caller
// then uses the fixed-tail sieves. When the part that cannot be cut already fills the
// window the run ends with ErrPromptTooLarge: retrying could only be rejected again.
func (s *runSession) shrinkToReportedWindow(cause error) (handled bool, err error) {
	var overflow *providers.ContextOverflowError
	a := s.agent
	sent := int(a.sentChars.Load())
	if !errors.As(cause, &overflow) || overflow.PromptTokens <= 0 || overflow.WindowTokens <= 0 || sent <= 0 {
		return false, nil
	}
	if !a.isLocalWorkload() {
		a.config.WindowTokens = overflow.WindowTokens // what the provider enforces beats what it published, and is a window where none was known
	}
	a.learnTokenRatio(sent, &proxy.TokenUsage{PromptTokens: overflow.PromptTokens})
	reserve := min(a.config.MaxTokens, overflow.WindowTokens/2)
	request := int(float64(sent) * float64(overflow.WindowTokens-reserve) / float64(overflow.PromptTokens))
	target := request - max(sent-historyMessagesChars(s.history), 0)
	shrunk, fits := shrinkHistory(s.history, target)
	if target <= 0 || !fits {
		return true, fmt.Errorf("%w: the system prompt, task and tools leave no room in the %d-token window (the request was %d tokens)",
			models.ErrPromptTooLarge, overflow.WindowTokens, overflow.PromptTokens)
	}
	s.reshape(func([]proxy.Message) []proxy.Message { return shrunk })
	a.adoptReportedWindow(overflow.WindowTokens)
	return true, nil
}

// adoptReportedWindow lowers the run's output cap and context budget to what a window the server reported allows, with
// the same local budget math the model's own metadata is turned into. An overflow that names a window smaller than the
// budget was sized for means the run started from stale metadata (a model whose stored window fell back to its training
// window): the turns after the recovery are then sized to the real window and the next large result does not overflow it
// again. It only ever lowers a value.
func (a *Agent) adoptReportedWindow(windowTokens int) {
	budget, err := orchestrator.LocalBudgetPolicy{}.Derive(models.ModelConfig{}, orchestrator.ContextResolution{ServingContext: windowTokens})
	if err != nil || budget.ContextBudget <= 0 {
		return
	}
	if a.config.ContextBudget > budget.ContextBudget || (a.config.MaxTokens > budget.MaxTokens && budget.MaxTokens > 0) {
		a.deps.Logger.Warn("context overflow: using the window the server reported",
			"window_tokens", windowTokens, "context_budget", a.config.ContextBudget, "to_context_budget", budget.ContextBudget)
	}
	if a.config.ContextBudget > budget.ContextBudget {
		a.config.ContextBudget = budget.ContextBudget
	}
	if budget.MaxTokens > 0 && a.config.MaxTokens > budget.MaxTokens {
		a.config.MaxTokens = budget.MaxTokens
	}
	a.lowerThinkBudgetToOutputCap()
}

// lowerThinkBudgetToOutputCap re-derives the local think-token budget from the (lowered) output cap, the same way it was
// derived at build (DefaultReasoningBudget): a budget taken from a stale cap bounds nothing (87381 tokens gives 29127,
// more than a 16384-token window holds). It only lowers it, and a budget the operator configured is left alone. The
// numeric ReasoningBudget (the spec's projection, which the stream interceptor and the stuck check read) moves with the
// spec, so the cut that stops a runaway stream is lowered too.
func (a *Agent) lowerThinkBudgetToOutputCap() {
	spec := &a.config.ReasoningSpec
	if spec.Mode != reasoning.ModeThinkTokens || a.config.ReasoningBudgetConfigured {
		return
	}
	if derived := DefaultReasoningBudget(a.config.MaxTokens); derived > 0 && derived < spec.Budget {
		a.deps.Logger.Warn("think budget lowered to the window the server reported", "from", spec.Budget, "to", derived)
		spec.Budget = derived
		a.config.ReasoningBudget = derived
	}
}

// HistoryChars sums the content length of every message — the request-size
// proxy shared by history truncation, the ICU pre-flight check, token
// accounting and the memory-flush budget. It counts raw Content only (not
// reasoning or tool-call arguments), matching every caller's existing basis.
func HistoryChars(history []proxy.Message) int {
	total := 0
	for _, m := range history {
		total += len(m.Content)
	}
	return total
}

// replayableMessages returns messages with every assistant tool call's arguments valid JSON. A model server parses the
// arguments of each call in the replayed history (llama.cpp answers HTTP 500 "Failed to parse tool call arguments as
// JSON" for one that does not parse), so a single malformed call stored earlier, such as one cut off by the output cap,
// would fail every later request of the conversation, including conversations stored before this check. The call's own
// tool result already tells the model what went wrong. The history itself is left as it is; only the copy that is sent
// is changed, and only when a call needs it.
func replayableMessages(messages []proxy.Message) []proxy.Message {
	var out []proxy.Message
	for i, m := range messages {
		fixed, changed := replayableToolCalls(m.ToolCalls)
		if !changed {
			continue
		}
		if out == nil {
			out = slices.Clone(messages)
		}
		out[i].ToolCalls = fixed
	}
	if out == nil {
		return messages
	}
	return out
}

func replayableToolCalls(calls []proxy.ToolCall) ([]proxy.ToolCall, bool) {
	var out []proxy.ToolCall
	for i, tc := range calls {
		args := tc.Function.Arguments
		if json.Valid([]byte(args)) && strings.HasPrefix(strings.TrimSpace(args), "{") {
			continue
		}
		if out == nil {
			out = slices.Clone(calls)
		}
		out[i].Function.Arguments = `{"_truncated":"arguments were cut off before the JSON was complete"}`
		if strings.TrimSpace(args) == "" {
			out[i].Function.Arguments = "{}"
		}
	}
	return out, out != nil
}
