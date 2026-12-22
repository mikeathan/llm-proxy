package assistant

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/assistant/profile"
	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

func sizedAgent(opts AgentOptions) *Agent {
	return NewAgent(&MockClient{}, &MockProvider{Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{
		Name: "read_file", Description: "read",
		Parameters: map[string]any{"type": "object", "properties": map[string]any{"path": map[string]string{"type": "string", "description": strings.Repeat("d", 1000)}}},
	}}}}, &MockEngine{}, opts)
}

func TestRequestLimit(t *testing.T) {
	learned := func(chars, tokens int) *orchestrator.Orchestrator {
		o := &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
		o.Ratios.Observe("m", chars, tokens)
		return o
	}
	cases := []struct {
		name string
		opts AgentOptions
		want int
	}{
		{"local before any observation uses the conservative default", AgentOptions{ContextBudget: 40000, WorkloadClass: models.WorkloadLocal, ModelName: "m"}, 30000},
		{"local with a dense learned ratio shrinks the allowance", AgentOptions{ContextBudget: 40000, WorkloadClass: models.WorkloadLocal, ModelName: "m", Orchestrator: learned(2800, 1000)}, 28000},
		{"local with prose keeps the nominal allowance", AgentOptions{ContextBudget: 40000, WorkloadClass: models.WorkloadLocal, ModelName: "m", Orchestrator: learned(4000, 1000)}, 40000},
		{"cloud is a history allowance and is never scaled", AgentOptions{ContextBudget: 40000, WorkloadClass: models.WorkloadCloud, ModelName: "m", Orchestrator: learned(2800, 1000)}, 40000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sizedAgent(tc.opts).requestLimit(); got != tc.want {
				t.Errorf("limit = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestMeasureRequest(t *testing.T) {
	history := []proxy.Message{{Role: proxy.UserRole, Content: strings.Repeat("x", 500)}}
	list, _ := sizedAgent(AgentOptions{}).deps.Provider.ListTools(context.Background())
	native, text := true, false
	cases := []struct {
		name        string
		opts        AgentOptions
		wantSchemas bool
	}{
		{"a local native request carries the tool schemas", AgentOptions{ContextBudget: 40000, WorkloadClass: models.WorkloadLocal, UseNativeTools: &native}, true},
		{"a text-mode request has them in its messages already", AgentOptions{ContextBudget: 40000, WorkloadClass: models.WorkloadLocal, UseNativeTools: &text}, false},
		{"cloud history is measured without them", AgentOptions{ContextBudget: 40000, WorkloadClass: models.WorkloadCloud, UseNativeTools: &native}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := sizedAgent(tc.opts)
			llmTools := list
			if !a.config.UseNativeTools {
				llmTools = nil
			}
			prepared, _ := a.prepareMessagesForTurn(history, list, llmTools)
			want := historyMessagesChars(prepared)
			if tc.wantSchemas {
				want += toolSchemaChars(list)
			}
			size := a.measureRequest(history, list)
			if size.chars != want {
				t.Errorf("chars = %d, want %d", size.chars, want)
			}
			if size.history != 500 {
				t.Errorf("history = %d, want 500", size.history)
			}
		})
	}
}

func TestShrinkHistory(t *testing.T) {
	msg := func(role models.ChatRole, n int) proxy.Message {
		return proxy.Message{Role: role, Content: strings.Repeat("c", n)}
	}
	head := []proxy.Message{msg(proxy.SystemRole, 100), msg(proxy.UserRole, 100), msg(proxy.UserRole, 100)}
	total := func(h []proxy.Message) int {
		n := 0
		for _, m := range h {
			n += messageChars(m)
		}
		return n
	}
	t.Run("a history that fits is returned as it is", func(t *testing.T) {
		h := append(slicesClone(head), msg(proxy.ToolRole, 400))
		got, fits := shrinkHistory(h, 5000)
		if !fits || total(got) != total(h) {
			t.Errorf("fits=%v total=%d", fits, total(got))
		}
	})
	t.Run("the oldest messages are cut first and the newest is kept whole", func(t *testing.T) {
		h := append(slicesClone(head), msg(proxy.ToolRole, 3000), msg(proxy.ToolRole, 3000), msg(proxy.ToolRole, 3000))
		got, fits := shrinkHistory(h, 6500)
		if !fits || total(got) > 6500 {
			t.Fatalf("fits=%v total=%d, want <= 6500", fits, total(got))
		}
		if len(got[len(got)-1].Content) != 3000 {
			t.Errorf("the newest result was cut to %d", len(got[len(got)-1].Content))
		}
		if len(got[3].Content) >= len(got[4].Content) {
			t.Errorf("the oldest (%d) must be cut harder than the next (%d)", len(got[3].Content), len(got[4].Content))
		}
		if total(h) != 300+9000 {
			t.Error("the caller's history must not be modified")
		}
	})
	t.Run("the head is never cut", func(t *testing.T) {
		got, _ := shrinkHistory(append(slicesClone(head), msg(proxy.ToolRole, 3000)), 200)
		for i := range head {
			if got[i].Content != head[i].Content {
				t.Errorf("head message %d was changed", i)
			}
		}
	})
	t.Run("a giant head message is cut once everything after it is at its floor, the system prompt never", func(t *testing.T) {
		paste := msg(proxy.UserRole, 200*1024) // a long paste in an earlier question; the newest question is the task
		h := []proxy.Message{msg(proxy.SystemRole, 100), paste, msg(proxy.AssistantRole, 100), msg(proxy.ToolRole, 3000), msg(proxy.UserRole, 50)}
		got, fits := shrinkHistory(h, 8000)
		if !fits || total(got) > 8000 {
			t.Fatalf("fits=%v total=%d, want <= 8000", fits, total(got))
		}
		if got[0].Content != h[0].Content {
			t.Error("the system prompt must never be cut")
		}
		if len(got[1].Content) >= len(paste.Content) || !strings.Contains(got[1].Content, strings.TrimSpace(sieveTruncationMarker)) {
			t.Errorf("the giant head message was not cut: %d chars", len(got[1].Content))
		}
		if len(got) != len(h) {
			t.Errorf("nothing is dropped: %d messages, want %d", len(got), len(h))
		}
	})
	t.Run("the head gives before the newest message", func(t *testing.T) {
		h := []proxy.Message{msg(proxy.SystemRole, 100), msg(proxy.UserRole, 100), msg(proxy.AssistantRole, 20000), msg(proxy.ToolRole, 3000)}
		got, fits := shrinkHistory(h, 6000)
		if !fits || len(got[3].Content) != 3000 {
			t.Errorf("fits=%v; the newest result was cut to %d while the head could give", fits, len(got[3].Content))
		}
	})
	t.Run("the newest is cut only when everything older is at its floor, and then not below its reserve", func(t *testing.T) {
		h := append(slicesClone(head), msg(proxy.ToolRole, 3000), msg(proxy.ToolRole, 9000))
		got, fits := shrinkHistory(h, 5000)
		if !fits || total(got) > 5000 {
			t.Fatalf("fits=%v total=%d", fits, total(got))
		}
		if n := len(got[len(got)-1].Content); n >= 9000 || n < newestResultReserveChars {
			t.Errorf("the newest result must be cut when nothing else can give, to no less than %d: %d", newestResultReserveChars, n)
		}
		// A target the reserve cannot meet is reported, not met by cutting the result the model is about to read to a fragment.
		got, fits = shrinkHistory(h, 3000)
		if fits || len(got[len(got)-1].Content) < newestResultReserveChars {
			t.Errorf("fits=%v, newest cut to %d: it must keep its reserve and say the history does not fit", fits, len(got[len(got)-1].Content))
		}
	})
	t.Run("a newest message that is not a tool result is cut to the floor as before", func(t *testing.T) {
		h := append(slicesClone(head), msg(proxy.ToolRole, 3000), msg(proxy.AssistantRole, 9000))
		got, fits := shrinkHistory(h, 3000)
		if !fits || len(got[len(got)-1].Content) >= newestResultReserveChars {
			t.Errorf("fits=%v newest=%d: only a tool result keeps a reserve", fits, len(got[len(got)-1].Content))
		}
	})
	t.Run("the question being worked on is not cut while it is in the head", func(t *testing.T) {
		h := []proxy.Message{msg(proxy.SystemRole, 100), msg(proxy.UserRole, 20000)}
		got, fits := shrinkHistory(h, 6000)
		if fits || len(got[1].Content) != 20000 {
			t.Errorf("fits=%v, question cut to %d; a question too big alone must stay whole and not fit", fits, len(got[1].Content))
		}
	})
	t.Run("a history that cannot fit says so", func(t *testing.T) {
		_, fits := shrinkHistory(append(slicesClone(head), msg(proxy.ToolRole, 3000)), 250)
		if fits {
			t.Error("head alone is 300 chars: 250 cannot be met")
		}
	})
	t.Run("tool-call arguments count but are never cut", func(t *testing.T) {
		call := proxy.Message{Role: proxy.AssistantRole, ToolCalls: []proxy.ToolCall{{Function: proxy.FunctionCall{Name: "write_file", Arguments: `{"content":"` + strings.Repeat("a", 2000) + `"}`}}}}
		got, fits := shrinkHistory(append(slicesClone(head), call, msg(proxy.ToolRole, 100)), 500)
		if fits {
			t.Error("2 KB of arguments cannot fit 500")
		}
		if got[3].ToolCalls[0].Function.Arguments != call.ToolCalls[0].Function.Arguments {
			t.Error("arguments must stay valid JSON, uncut")
		}
	})
}

func slicesClone(h []proxy.Message) []proxy.Message { return append([]proxy.Message(nil), h...) }

func TestLearnTokenRatio(t *testing.T) {
	usage := &proxy.TokenUsage{PromptTokens: 1000}
	t.Run("a local run teaches the store its model's ratio", func(t *testing.T) {
		o := &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
		a := sizedAgent(AgentOptions{WorkloadClass: models.WorkloadLocal, ModelName: "m", Orchestrator: o})
		a.learnTokenRatio(2800, usage)
		if got := o.Ratios.CharsPerToken("m"); got != 2.8 {
			t.Errorf("ratio = %v, want 2.8", got)
		}
	})
	t.Run("a cloud run whose window is not known does not: nothing reads its ratio", func(t *testing.T) {
		o := &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
		sizedAgent(AgentOptions{WorkloadClass: models.WorkloadCloud, ModelName: "m", Orchestrator: o}).learnTokenRatio(2800, usage)
		if got := o.Ratios.CharsPerToken("m"); got != orchestrator.DefaultCharsPerToken {
			t.Errorf("ratio = %v, want the default", got)
		}
	})
	t.Run("a cloud run whose window is known does", func(t *testing.T) {
		o := &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
		sizedAgent(AgentOptions{WorkloadClass: models.WorkloadCloud, ModelName: "m", Orchestrator: o, WindowTokens: 32000}).learnTokenRatio(2800, usage)
		if got := o.Ratios.CharsPerToken("m"); got != 2.8 {
			t.Errorf("ratio = %v, want 2.8", got)
		}
	})
	t.Run("no orchestrator and no usage are safe", func(t *testing.T) {
		a := sizedAgent(AgentOptions{WorkloadClass: models.WorkloadLocal, ModelName: "m"})
		a.learnTokenRatio(2800, usage)
		a.learnTokenRatio(2800, nil)
	})
}

func textStream(text string) <-chan *proxy.ChatResponse {
	ch := make(chan *proxy.ChatResponse, 1)
	ch <- &proxy.ChatResponse{Choices: []proxy.Choice{{Delta: proxy.Message{Content: text}}}}
	close(ch)
	return ch
}

func bulkyHistory(results, size int) []proxy.Message {
	h := []proxy.Message{{Role: proxy.SystemRole, Content: "system prompt"}, {Role: proxy.UserRole, Content: "task: summarise the pages"}}
	for i := range results {
		id := fmt.Sprintf("t%d", i)
		h = append(h,
			proxy.Message{Role: proxy.AssistantRole, ToolCalls: []proxy.ToolCall{{ID: id, Type: "function", Function: proxy.FunctionCall{Name: "read_file", Arguments: "{}"}}}},
			proxy.Message{Role: proxy.ToolRole, ToolCallID: id, Content: strings.Repeat("r", size)})
	}
	return h
}

// A rejected request names how many tokens it was and the window the server enforces, so the recovery cuts the history
// to fit that window in one step instead of keeping a fixed number of messages and trying again.
func TestAgent_ContextOverflowRecoversInOneStep(t *testing.T) {
	// A cloud provider that rejects with counts is answered the same way, whether or not its window was known before (0: it was not).
	t.Run("local", func(t *testing.T) { overflowRecoversInOneStep(t, models.WorkloadLocal) })
	t.Run("cloud", func(t *testing.T) { overflowRecoversInOneStep(t, models.WorkloadCloud) })
}

func overflowRecoversInOneStep(t *testing.T, workload models.WorkloadClass) {
	t.Helper()
	const prompt, window, maxTokens = 30000, 16384, 2000
	var sent []int
	client := &MockClient{
		StreamFunc: func(_ context.Context, req proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
			sent = append(sent, sentRequestChars(req))
			if len(sent) == 1 {
				return nil, fmt.Errorf("stream: %w", &providers.ContextOverflowError{PromptTokens: prompt, WindowTokens: window})
			}
			return textStream("done"), nil
		},
	}
	o := &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
	agent := NewAgent(client, &MockProvider{}, &MockEngine{}, AgentOptions{
		MaxSteps: 5, ModelName: "m", WorkloadClass: workload, ContextBudget: 1_000_000, MaxResponseTokens: maxTokens, Orchestrator: o,
	})
	reply, _, err := agent.Execute(context.Background(), bulkyHistory(10, 6000))
	if err != nil || !strings.Contains(reply, "done") {
		t.Fatalf("reply %q, err %v", reply, err)
	}
	if len(sent) != 2 {
		t.Fatalf("one rejection and one retry expected, got %d requests", len(sent))
	}
	if want := int(float64(sent[0]) * float64(window-maxTokens) / prompt); sent[1] > want {
		t.Errorf("the retry is %d characters, want at most %d (the window less the output reserve)", sent[1], want)
	}
	if got, want := o.Ratios.CharsPerToken("m"), float64(sent[0])/prompt; got != want {
		t.Errorf("learned ratio = %v, want %v from the rejected request", got, want)
	}
}

// When even the part that cannot be cut (system prompt, task, tool schemas) is over the window, no recovery can help,
// so the run ends at once and says why instead of retrying.
func TestAgent_ContextOverflowFailsFastWhenTheFixedPartIsTooBig(t *testing.T) {
	calls := 0
	client := &MockClient{
		StreamFunc: func(context.Context, proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
			calls++
			return nil, &providers.ContextOverflowError{PromptTokens: 30000, WindowTokens: 16384}
		},
	}
	agent := NewAgent(client, &MockProvider{}, &MockEngine{}, AgentOptions{
		MaxSteps: 5, ModelName: "m", WorkloadClass: models.WorkloadLocal, ContextBudget: 1_000_000, MaxResponseTokens: 2000,
	})
	history := []proxy.Message{{Role: proxy.SystemRole, Content: "s"}, {Role: proxy.UserRole, Content: strings.Repeat("t", 200_000)}}
	_, _, err := agent.Execute(context.Background(), history)
	if !errors.Is(err, models.ErrPromptTooLarge) {
		t.Fatalf("want ErrPromptTooLarge, got %v", err)
	}
	if calls != 1 {
		t.Errorf("a request that cannot fit must not be retried, got %d calls", calls)
	}
}

// BenchmarkMeasureRequest is the per-turn cost of sizing the request: preparing the messages and marshalling the tool
// schemas, for a 40-message history and twelve tools.
func BenchmarkMeasureRequest(b *testing.B) {
	tools := make([]proxy.Tool, 12)
	for i := range tools {
		tools[i] = proxy.Tool{Type: "function", Function: proxy.FunctionSchema{
			Name: fmt.Sprintf("tool_%d", i), Description: strings.Repeat("d", 200),
			Parameters: map[string]any{"type": "object", "properties": map[string]any{"path": map[string]string{"type": "string", "description": strings.Repeat("p", 300)}}},
		}}
	}
	native := true
	a := NewAgent(&MockClient{}, &MockProvider{Tools: tools}, &MockEngine{}, AgentOptions{ContextBudget: 40000, WorkloadClass: models.WorkloadLocal, UseNativeTools: &native})
	history := bulkyHistory(40, 3000)
	b.ReportAllocs()
	for b.Loop() {
		a.measureRequest(history, tools)
	}
}

// The sieve prunes to the same limit the over-budget decision used, so a local model whose tokens cost more than the
// nominal ratio is pruned further, not just told it is over.
func TestApplyPhysicalSieve_UsesTheScaledLimit(t *testing.T) {
	o := &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
	o.Ratios.Observe("m", 2000, 1000) // 2.0 chars per token: half the nominal 4.0
	a := sizedAgent(AgentOptions{ContextBudget: 10000, WorkloadClass: models.WorkloadLocal, ModelName: "m", Orchestrator: o})
	got := a.applyPhysicalSieve(bulkyHistory(20, 300), 0)
	if total := historyMessagesChars(got); total > 5000 {
		t.Errorf("history is %d characters, want at most the scaled limit of 5000", total)
	}
}

// An overflow that reports the server's window shows the run started with a stale budget (a model whose metadata fell
// back to the training window); the run lowers its budget to that window, so the turns after the recovery are sized to
// it and the next large result does not overflow it again. It never raises a budget.
func TestAgent_ContextOverflowAdoptsTheReportedWindow(t *testing.T) {
	run := func(t *testing.T, budget, maxTokens int) *Agent {
		t.Helper()
		calls := 0
		client := &MockClient{StreamFunc: func(context.Context, proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
			calls++
			if calls == 1 {
				return nil, fmt.Errorf("stream: %w", &providers.ContextOverflowError{PromptTokens: 17155, WindowTokens: 16384})
			}
			return textStream("done"), nil
		}}
		o := &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
		agent := NewAgent(client, &MockProvider{}, &MockEngine{}, AgentOptions{
			MaxSteps: 5, ModelName: "m", WorkloadClass: models.WorkloadLocal, ContextBudget: budget, MaxResponseTokens: maxTokens, Orchestrator: o,
		})
		if _, _, err := agent.Execute(context.Background(), bulkyHistory(10, 6000)); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		return agent
	}

	t.Run("a budget from the training window is lowered to the server's", func(t *testing.T) {
		agent := run(t, 699052, 87381) // what a 262144-token training window gives, against a 16384-token server
		if agent.config.ContextBudget != 49152 || agent.config.MaxTokens != 4096 {
			t.Errorf("budget %d, max tokens %d; want 49152 and 4096 (a 16384-token window)", agent.config.ContextBudget, agent.config.MaxTokens)
		}
	})
	t.Run("a budget already inside the window is left alone", func(t *testing.T) {
		agent := run(t, 30000, 2000)
		if agent.config.ContextBudget != 30000 || agent.config.MaxTokens != 2000 {
			t.Errorf("budget %d, max tokens %d; want them unchanged", agent.config.ContextBudget, agent.config.MaxTokens)
		}
	})
}

// The think budget is derived from the output cap, so when the overflow lowers the cap to the real window the budget is
// lowered with it: a run that started from the training window's 87381 tokens (a 29127-token thinking budget, no bound
// at all on a 16384-token window) ends up with the 1365 the window gives. A budget that was set by hand is the
// operator's and stays, and a budget already below the derived one is not raised.
func TestAgent_ContextOverflowRederivesTheThinkBudget(t *testing.T) {
	run := func(t *testing.T, opts AgentOptions) *Agent {
		t.Helper()
		calls := 0
		client := &MockClient{StreamFunc: func(context.Context, proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
			calls++
			if calls == 1 {
				return nil, fmt.Errorf("stream: %w", &providers.ContextOverflowError{PromptTokens: 17155, WindowTokens: 16384})
			}
			return textStream("done"), nil
		}}
		opts.MaxSteps, opts.ModelName, opts.WorkloadClass = 5, "m", models.WorkloadLocal
		opts.Orchestrator = &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
		agent := NewAgent(client, &MockProvider{}, &MockEngine{}, opts)
		if _, _, err := agent.Execute(context.Background(), bulkyHistory(10, 6000)); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		return agent
	}

	t.Run("a budget derived from a stale output cap follows the window", func(t *testing.T) {
		agent := run(t, AgentOptions{ContextBudget: 699052, MaxResponseTokens: 87381})
		if agent.config.ReasoningSpec.Budget != 1365 {
			t.Errorf("think budget %d, want 1365 (a 4096-token output cap)", agent.config.ReasoningSpec.Budget)
		}
		if agent.config.ReasoningBudget != 1365 || agent.interceptorReasoningBudget() != 1365*interceptorReasoningFactor {
			t.Errorf("the numeric budget (%d) and the interceptor's cut (%d) must follow the spec", agent.config.ReasoningBudget, agent.interceptorReasoningBudget())
		}
	})
	t.Run("a budget set by hand stays", func(t *testing.T) {
		agent := run(t, AgentOptions{ContextBudget: 699052, MaxResponseTokens: 87381, ReasoningBudget: 6000})
		if agent.config.ReasoningSpec.Budget != 6000 {
			t.Errorf("think budget %d, want the configured 6000", agent.config.ReasoningSpec.Budget)
		}
	})
	t.Run("a budget already below the derived one is not raised", func(t *testing.T) {
		agent := run(t, AgentOptions{ContextBudget: 30000, MaxResponseTokens: 2000})
		if agent.config.ReasoningSpec.Budget != 666 {
			t.Errorf("think budget %d, want 666 (2000/3), unchanged", agent.config.ReasoningSpec.Budget)
		}
	})
}

// catalogTools is every built-in tool by name, plus the delegate tool and one a stack offers: the whole set a run can
// be shown.
func catalogTools() []proxy.Tool {
	var out []proxy.Tool
	for _, category := range models.ToolCategories() {
		for _, name := range models.ToolsInCategory(category) {
			out = append(out, proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: name, Description: name + " does things"}})
		}
	}
	return append(out, proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: "stack_offered_tool", Description: "a stack's tool"}})
}

// firstRequest runs an agent to its first request and returns what that request carried.
func firstRequest(t *testing.T, opts AgentOptions) proxy.ChatRequest {
	t.Helper()
	var first *proxy.ChatRequest
	client := &MockClient{StreamFunc: func(_ context.Context, req proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
		if first == nil {
			first = &req
		}
		return textStream("done"), nil
	}}
	native := true
	opts.UseNativeTools = &native
	opts.MaxSteps = 3
	agent := NewAgent(client, &MockProvider{Tools: catalogTools()}, &MockEngine{}, opts)
	if _, _, err := agent.Execute(context.Background(), []proxy.Message{{Role: proxy.SystemRole, Content: "s"}, {Role: proxy.UserRole, Content: "hi"}}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if first == nil {
		t.Fatal("no request was sent")
	}
	return *first
}

func requestToolNames(req proxy.ChatRequest) []string {
	out := make([]string, len(req.Tools))
	for i, tool := range req.Tools {
		out[i] = tool.Function.Name
	}
	return out
}

// A local model served with a window smaller than 16384 tokens cannot hold every tool's description and schema
// (2026-11-21: an 8192-token Inkling run was 8724 tokens before the question), so a chat on one is shown the everyday
// core. A run that names its own tools (an allow list) keeps them; an automation is never trimmed, because nobody is
// there to see that a tool its task needs was left out (it fails with the too-large error instead); and a cloud budget
// is a cost allowance, never a window.
func TestNewAgent_ASmallLocalWindowOffersTheCoreTools(t *testing.T) {
	const window8kBudget, window8kOutput = 21848, 2730   // what an 8192-token window derives
	const window16kBudget, window16kOutput = 49152, 4096 // what a 16384-token window derives
	// What a run is shown when nothing is trimmed: the guardrails and the profile still decide (the default config
	// switches search and fetch off, and the default profile names no helpers, so the delegate tool is hidden).
	untrimmed := requestToolNames(firstRequest(t, AgentOptions{WorkloadClass: models.WorkloadCloud, ContextBudget: window8kBudget, MaxResponseTokens: 8192}))
	core := slices.DeleteFunc(slices.Clone(untrimmed), func(name string) bool { return !toolpolicy.KeptOnSmallWindow(name) })
	if len(core) == 0 || len(core) == len(untrimmed) {
		t.Fatalf("the fixture must hold both core and other tools: %v", untrimmed)
	}

	t.Run("an 8k local run gets the core tools only", func(t *testing.T) {
		req := firstRequest(t, AgentOptions{WorkloadClass: models.WorkloadLocal, ContextBudget: window8kBudget, MaxResponseTokens: window8kOutput})
		got := requestToolNames(req)
		if !slices.Equal(got, core) {
			t.Errorf("offered %v, want the core tools %v", got, core)
		}
		for _, want := range []string{models.ToolFileRead, models.ToolMemorySearch, models.ToolMemoryUpdate, models.ToolSystemError} {
			if !slices.Contains(got, want) {
				t.Errorf("%s must stay on a small window; offered %v", want, got)
			}
		}
		system := req.Messages[0].Content
		for _, gone := range []string{models.ToolScheduleReminder, models.ToolNewsroomFollow, models.ToolNetworkScan, "stack_offered_tool"} {
			if slices.Contains(got, gone) || strings.Contains(system, gone) {
				t.Errorf("%s must be left out of both the tools and the system prompt's reference", gone)
			}
		}
	})
	t.Run("an allow list is the run's own choice and is kept", func(t *testing.T) {
		req := firstRequest(t, AgentOptions{WorkloadClass: models.WorkloadLocal, ContextBudget: window8kBudget, MaxResponseTokens: window8kOutput,
			AllowedTools: []string{models.ToolScheduleReminder, models.ToolFileRead}})
		if got := requestToolNames(req); !slices.Contains(got, models.ToolScheduleReminder) || !slices.Contains(got, models.ToolFileRead) {
			t.Errorf("the allowed tools must all be offered, got %v", got)
		}
	})
	t.Run("an automation on an 8k window is not trimmed", func(t *testing.T) {
		req := firstRequest(t, AgentOptions{WorkloadClass: models.WorkloadLocal, ContextBudget: window8kBudget, MaxResponseTokens: window8kOutput,
			Channel: ChannelAutomation})
		if got := requestToolNames(req); !slices.Equal(got, untrimmed) {
			t.Errorf("offered %v, want every tool %v", got, untrimmed)
		}
	})
	t.Run("a 16k local run gets every tool", func(t *testing.T) {
		req := firstRequest(t, AgentOptions{WorkloadClass: models.WorkloadLocal, ContextBudget: window16kBudget, MaxResponseTokens: window16kOutput})
		if got := requestToolNames(req); !slices.Equal(got, untrimmed) {
			t.Errorf("offered %v, want every tool %v", got, untrimmed)
		}
	})
	t.Run("a cloud run is never trimmed", func(t *testing.T) {
		if !slices.Contains(untrimmed, models.ToolScheduleReminder) || !slices.Contains(untrimmed, "stack_offered_tool") {
			t.Errorf("a cloud run with a small budget must keep every tool, got %v", untrimmed)
		}
	})
}

// manifestTools is every built-in tool as a run is shown it: the description and schema its manifest gives.
func manifestTools(t *testing.T) []proxy.Tool {
	t.Helper()
	var out []proxy.Tool
	for _, category := range models.ToolCategories() {
		for _, name := range models.ToolsInCategory(category) {
			params, desc, err := tools.LoadManifestAsTool(category, name)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			out = append(out, proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: name, Description: desc, Parameters: params}})
		}
	}
	return out
}

// The first request of a General chat on an 8192-token local window, measured with the real prompt and the real tool manifests,
// fits the window. It failed on vertex before the question was read (2026-11-21, 8724 tokens). The memory block is the one part
// that gives way (elasticMemoryChars, ADR-0126), so the guard is the fixed parts alone: system prompt, tool schemas and the save
// guidance, with the memory floor and the room kept for the conversation, must fit. A new core tool or a longer prompt that
// breaks that fails here; one that only squeezes memory is logged in the ledger below, not failed.
// The limit is taken at the default 3.0 characters a token, which a model's first request is sized by; the ratio a model's own
// counts teach is higher for this mostly-prose request (Inkling: 3.9), which leaves the conversation about a quarter of the window.
func TestFirstChatRequest_FitsAnEightKWindow(t *testing.T) {
	const budget, maxTokens = 21848, 2730 // what an 8192-token window derives
	catalog, err := profile.NewCatalog("", logging.NewNopLogger())
	if err != nil {
		t.Fatal(err)
	}
	general, ok := catalog.Get("general")
	if !ok {
		t.Fatal("the general profile is missing")
	}
	native := true
	opts := AgentOptions{WorkloadClass: models.WorkloadLocal, ContextBudget: budget, MaxResponseTokens: maxTokens, Profile: general, UseNativeTools: &native}
	agent := NewAgent(&MockClient{}, &MockProvider{}, &MockEngine{}, opts)
	// automation_journal is listed only for an automation that keeps a journal (models.IsJournalRun), never in a chat.
	excluded := append(general.ExcludedTools(), models.ToolAutomationJournal)
	offered, err := toolpolicy.SmallWindowTools(&MockProvider{Tools: slices.DeleteFunc(manifestTools(t), func(tool proxy.Tool) bool {
		return slices.Contains(excluded, tool.Function.Name)
	})}).ListTools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	head := prompts.BuildSystemMessage(BuildSystemPrompt(nil, "", general, true), true, "Europe/London") + "\n\n" + prompts.MemorySaveGuidance
	headOnly := []proxy.Message{{Role: proxy.SystemRole, Content: head}}
	fixed := agent.measureRequest(headOnly, offered)
	capChars := hotMemoryCharBudget(budget, models.WorkloadLocal)
	reserve := int(float64(fixed.limit) * hotMemoryConversationShare)

	// The ledger: every part of the first request, and what is left for memory.
	t.Logf("%d tools: %d chars of schema; head system message with save guidance: %d; limit %d", len(offered), toolSchemaChars(offered), len(head), fixed.limit)
	t.Logf("fixed parts %d; memory floor %d, cap %d; conversation room %d; memory it gets at 3.0 chars/token: %d", fixed.chars, hotMemoryMinChars, capChars, reserve, elasticMemoryChars(capChars, fixed.limit, fixed.chars, reserve))
	t.Logf("margin for the fixed parts with the floor and the conversation room: %d chars", fixed.limit-fixed.chars-hotMemoryMinChars-reserve)

	if need := fixed.chars + hotMemoryMinChars + reserve; need > fixed.limit {
		t.Errorf("the fixed parts (%d) with the memory floor (%d) and the room for the conversation (%d) are %d characters, over the %d an 8192-token window allows",
			fixed.chars, hotMemoryMinChars, reserve, need, fixed.limit)
	}
	memory := strings.Repeat("m", elasticMemoryChars(capChars, fixed.limit, fixed.chars, reserve))
	full := agent.measureRequest([]proxy.Message{{Role: proxy.SystemRole, Content: head + "\n\n" + memory}, {Role: proxy.UserRole, Content: "what can you do?"}}, offered)
	if full.over() {
		t.Errorf("the first request is %d characters with memory at its elastic size, over the %d allowed", full.chars, full.limit)
	}
}

// A message about a 3D scene carries the scene extras (ADR-0129): on an 8k window, with memory at its floor and every extra taught, the first request still fits.
func TestFirstChatRequest_FitsAnEightKWindowWithTheSceneNote(t *testing.T) {
	const budget, maxTokens = 21848, 2730
	catalog, err := profile.NewCatalog("", logging.NewNopLogger())
	if err != nil {
		t.Fatal(err)
	}
	general, _ := catalog.Get("general")
	native := true
	agent := NewAgent(&MockClient{}, &MockProvider{}, &MockEngine{}, AgentOptions{WorkloadClass: models.WorkloadLocal, ContextBudget: budget, MaxResponseTokens: maxTokens, Profile: general, UseNativeTools: &native})
	excluded := append(general.ExcludedTools(), models.ToolAutomationJournal)
	offered, err := toolpolicy.SmallWindowTools(&MockProvider{Tools: slices.DeleteFunc(manifestTools(t), func(tool proxy.Tool) bool {
		return slices.Contains(excluded, tool.Function.Name)
	})}).ListTools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	head := prompts.BuildSystemMessage(BuildSystemPrompt(nil, "", general, true), true, "Europe/London") + "\n\n" + prompts.MemorySaveGuidance
	question := "make a 3d scene of a solar system with a label for each planet\n\n" + prompts.HelpersNote + "\n\n" + prompts.SceneTopicsNote()
	req := agent.measureRequest([]proxy.Message{{Role: proxy.SystemRole, Content: head + "\n\n" + strings.Repeat("m", hotMemoryMinChars)}, {Role: proxy.UserRole, Content: question}}, offered)
	t.Logf("scene note %d chars, helpers note %d; request %d of %d", len(prompts.SceneTopicsNote()), len(prompts.HelpersNote), req.chars, req.limit)
	if req.over() {
		t.Errorf("a 3D scene question with every extra taught is %d characters, over the %d an 8192-token window allows", req.chars, req.limit)
	}
}

// Memory gives way on a small window and only there: every window that fits keeps today's cap, and the floor holds.
func TestElasticMemoryChars(t *testing.T) {
	cases := []struct {
		name                string
		capChars, limit, fx int
		want                int
	}{
		{"a 16k window keeps the cap", 3500, 32000, 14700, 3500},
		{"a 32k window keeps the cap", 6000, 60000, 14700, 6000},
		{"8k at the observed ratio keeps the cap", 1747, 28402, 14637, 1747},
		{"8k at the default ratio gives memory up for the conversation", 1747, 16386, 14637, 1094},
		{"the floor holds when the fixed parts leave nothing", 1747, 16386, 16000, hotMemoryMinChars},
		{"no known limit keeps the cap", 2000, 0, 14700, 2000},
	}
	for _, tc := range cases {
		if got := elasticMemoryChars(tc.capChars, tc.limit, tc.fx, int(float64(tc.limit)*hotMemoryConversationShare)); got != tc.want {
			t.Errorf("%s: elasticMemoryChars(%d, %d, %d) = %d, want %d", tc.name, tc.capChars, tc.limit, tc.fx, got, tc.want)
		}
	}
}

// The guard against the prompt cache regressing: each call's usage line says how much of the prompt was reused and
// whether the request started a chat, so a journal query can read new-chat reuse without parsing anything else.
func TestRecordUsage_LogsCacheReuse(t *testing.T) {
	newAgent := func() (*Agent, *captureLogger) {
		buf := newCaptureLogger(16 * 1024)
		return sizedAgent(AgentOptions{WorkloadClass: models.WorkloadCloud, ModelName: "m", Logger: buf}), buf
	}
	firstRequest := proxy.ChatRequest{Messages: []proxy.Message{
		{Role: proxy.SystemRole, Content: "system"}, {Role: proxy.UserRole, Content: "hello"}}}
	laterRequest := proxy.ChatRequest{Messages: append(slicesClone(firstRequest.Messages),
		proxy.Message{Role: proxy.AssistantRole, Content: "hi"}, proxy.Message{Role: proxy.UserRole, Content: "more"})}

	t.Run("a new chat that reused nearly all of its prompt", func(t *testing.T) {
		a, buf := newAgent()
		a.noteSent(firstRequest)
		a.recordUsage(context.Background(), &proxy.TokenUsage{PromptTokens: 7107, CachedTokens: 7103, CompletionTokens: 20})
		for _, want := range []string{"llm call usage", "new_chat true", "reused_pct 99", "uncached_tokens 4"} {
			if !strings.Contains(buf.String(), want) {
				t.Errorf("log lacks %q:\n%s", want, buf.String())
			}
		}
	})
	t.Run("a later turn is not a new chat, and a cold call shows no reuse", func(t *testing.T) {
		a, buf := newAgent()
		a.noteSent(laterRequest)
		a.recordUsage(context.Background(), &proxy.TokenUsage{PromptTokens: 3000})
		for _, want := range []string{"new_chat false", "reused_pct 0", "uncached_tokens 3000"} {
			if !strings.Contains(buf.String(), want) {
				t.Errorf("log lacks %q:\n%s", want, buf.String())
			}
		}
	})
	t.Run("a call that reports no prompt tokens does not divide by zero", func(t *testing.T) {
		a, buf := newAgent()
		a.noteSent(firstRequest)
		a.recordUsage(context.Background(), &proxy.TokenUsage{})
		if !strings.Contains(buf.String(), "reused_pct 0") {
			t.Errorf("want reused_pct 0:\n%s", buf.String())
		}
	})
}

// A call's time to first byte and its whole duration are logged next to its tokens, so a slow cloud model reads from
// the same line as its cache reuse. A call that did not stream has no first byte to report.
func TestRecordUsage_LogsTimings(t *testing.T) {
	buf := newCaptureLogger(16 * 1024)
	a := sizedAgent(AgentOptions{WorkloadClass: models.WorkloadCloud, ModelName: "m", Logger: buf})
	a.noteSent(proxy.ChatRequest{Messages: []proxy.Message{{Role: proxy.UserRole, Content: "hi"}}})
	a.recordUsageTimed(context.Background(), &proxy.TokenUsage{PromptTokens: 10}, 1500*time.Millisecond)
	for _, want := range []string{"ttfb_ms 1500", "call_ms "} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("log lacks %q:\n%s", want, buf.String())
		}
	}
	buf2 := newCaptureLogger(16 * 1024)
	b := sizedAgent(AgentOptions{WorkloadClass: models.WorkloadCloud, ModelName: "m", Logger: buf2})
	b.recordUsage(context.Background(), &proxy.TokenUsage{PromptTokens: 10})
	if !strings.Contains(buf2.String(), "ttfb_ms 0") {
		t.Errorf("a call without a stream should log ttfb_ms 0:\n%s", buf2.String())
	}
}

// Through the real send and read path: a model that takes 40 ms to say its first word logs a first byte of at least
// that, measured from when the request left, not from when the stream was opened.
func TestProcessStream_LogsTimeToFirstByte(t *testing.T) {
	buf := newCaptureLogger(16 * 1024)
	client := &MockClient{StreamFunc: func(context.Context, proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
		ch := make(chan *proxy.ChatResponse, 1)
		go func() {
			time.Sleep(40 * time.Millisecond)
			ch <- &proxy.ChatResponse{Choices: []proxy.Choice{{Delta: proxy.Message{Content: "hello"}}}}
			close(ch)
		}()
		return ch, nil
	}}
	a := NewAgent(client, &MockProvider{}, &MockEngine{}, AgentOptions{WorkloadClass: models.WorkloadCloud, ModelName: "m", Logger: buf})
	ch, err := a.sendStream(context.Background(), proxy.ChatRequest{Messages: []proxy.Message{{Role: proxy.UserRole, Content: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	var msg proxy.Message
	if err := a.processStream(context.Background(), ch, &msg, false, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "llm call timing") {
		t.Errorf("a provider that reports no usage still logs its timing:\n%s", buf.String())
	}
	m := regexp.MustCompile(`ttfb_ms (\d+)`).FindStringSubmatch(buf.String())
	if m == nil {
		t.Fatalf("no usage line with ttfb_ms:\n%s", buf.String())
	}
	if ms, _ := strconv.Atoi(m[1]); ms < 40 {
		t.Errorf("ttfb_ms = %d, want at least 40", ms)
	}
}

// A tool hint is kept only for a tool the run is really shown, so the question is put to the built agent: a small local window leaves a
// stack's tool out, and the registry's wider list must not say otherwise.
func TestAgent_OffersOnlyWhatTheRunIsShown(t *testing.T) {
	ctx := context.Background()
	cloud := offerAgent(AgentOptions{WorkloadClass: models.WorkloadCloud, ContextBudget: 21848, MaxResponseTokens: 8192})
	small := offerAgent(AgentOptions{WorkloadClass: models.WorkloadLocal, ContextBudget: 21848, MaxResponseTokens: 2730})
	excluded := offerAgent(AgentOptions{WorkloadClass: models.WorkloadCloud, ContextBudget: 21848, MaxResponseTokens: 8192, ExcludedTools: []string{"stack_offered_tool"}})
	if !cloud.Offers(ctx, "stack_offered_tool") {
		t.Error("an unconstrained run was not offered the stack tool")
	}
	if small.Offers(ctx, "stack_offered_tool") {
		t.Error("a small-window run was offered a stack tool it is trimmed of")
	}
	if excluded.Offers(ctx, "stack_offered_tool") {
		t.Error("an excluded tool was offered")
	}
	if cloud.Offers(ctx, "no_such_tool") {
		t.Error("an unknown tool was offered")
	}
}

func offerAgent(opts AgentOptions) *Agent {
	return NewAgent(&MockClient{}, &MockProvider{Tools: catalogTools()}, &MockEngine{}, opts)
}
