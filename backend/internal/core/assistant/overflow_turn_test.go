package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/failures"
	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// lengthCutStream is a stream that thinks and is then cut by the cap before it writes an answer or a call: what a model sends
// when the request leaves it no room (conv_20261220212749, call 4: 15,344 prompt + 1,040 completion = 16,384).
func lengthCutStream() <-chan *proxy.ChatResponse {
	ch := make(chan *proxy.ChatResponse, 2)
	ch <- &proxy.ChatResponse{Choices: []proxy.Choice{{Delta: proxy.Message{ReasoningContent: "Let me think about the architecture"}}}}
	ch <- &proxy.ChatResponse{Choices: []proxy.Choice{{FinishReason: "length"}}}
	close(ch)
	return ch
}

func answerStream(text string) <-chan *proxy.ChatResponse {
	ch := make(chan *proxy.ChatResponse, 1)
	ch <- &proxy.ChatResponse{Choices: []proxy.Choice{{Delta: proxy.Message{Content: text}, FinishReason: "stop"}}}
	close(ch)
	return ch
}

// overflowAgent is a local native-tools chat whose model takes the XML retry (prefill), on a 16k window's budget.
func overflowAgent(client *MockClient, tools []proxy.Tool) *Agent {
	native := true
	return NewAgent(client, &MockProvider{UseNative: &native, Tools: tools}, &MockEngine{Result: "ok"}, AgentOptions{
		WorkloadClass: models.WorkloadLocal, ContextBudget: 49152, MaxResponseTokens: 4096, MaxSteps: 6,
		UseNativeTools: &native, UsePrefill: true,
	})
}

// A turn that ends on the length cap with nothing written, on a request already over its limit, ran out of room: it is an
// overflow for the sieve, not a format failure, so no XML retry and no non-streaming call is sent for it.
func TestEmptyLengthTurnOverTheLimit_IsAnOverflowNotAnXMLRetry(t *testing.T) {
	streams, chats := 0, 0
	client := &MockClient{
		StreamFunc: func(context.Context, proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
			streams++
			return lengthCutStream(), nil
		},
		ChatFunc: func(context.Context, proxy.ChatRequest) (*proxy.ChatResponse, error) {
			chats++
			return nil, errors.New("must not be called")
		},
	}
	tools := []proxy.Tool{fatTool(models.ToolFileRead, "path")}
	a := overflowAgent(client, tools)
	history := []proxy.Message{
		{Role: proxy.SystemRole, Content: strings.Repeat("s", a.requestLimit()+1000)},
		{Role: proxy.UserRole, Content: "build the script"},
	}
	_, err := a.computeNextResponse(context.Background(), history, tools, "")
	if !failures.IsContextSizeError(err) {
		t.Fatalf("an empty turn cut by length on an over-limit request must be a context-size error, got %v", err)
	}
	var typed *providers.ContextOverflowError
	if errors.As(err, &typed) {
		t.Fatalf("the error must carry no server counts: the shrinker would size from them, got %v", err)
	}
	if streams != 1 || chats != 0 {
		t.Fatalf("no retry may be sent for an overflow: %d streams, %d chats", streams, chats)
	}

	// A cloud budget is a cost allowance, not a window: the same turn on a cloud run keeps its retry chain.
	cloud := overflowAgent(client, tools)
	cloud.config.WorkloadClass = models.WorkloadCloud
	if _, err := cloud.computeNextResponse(context.Background(), history, tools, ""); errors.Is(err, errTurnOutOfRoom) {
		t.Fatal("a cloud run must not treat an empty length turn as a window overflow")
	}
}

// The same empty length turn on a request within its limit is the output cap, not the window: the retry chain is unchanged.
func TestEmptyLengthTurnWithinTheLimit_KeepsTheXMLRetry(t *testing.T) {
	streams := 0
	client := &MockClient{StreamFunc: func(context.Context, proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
		streams++
		if streams == 1 {
			return lengthCutStream(), nil
		}
		return answerStream("Here it is."), nil
	}}
	tools := []proxy.Tool{fatTool(models.ToolFileRead, "path")}
	a := overflowAgent(client, tools)
	history := []proxy.Message{{Role: proxy.SystemRole, Content: "short"}, {Role: proxy.UserRole, Content: "hi"}}
	msg, err := a.computeNextResponse(context.Background(), history, tools, "")
	if err != nil || streams != 2 || !strings.Contains(msg.Content, "Here it is.") {
		t.Fatalf("a within-limit empty turn keeps the XML retry: streams=%d msg=%q err=%v", streams, msg.Content, err)
	}
}

// The XML retry renders the whole tool manual into the prompt. When that request alone is over the limit it is never sent: the
// turn returns the stuck signal for the nag recovery, as a native-only model's empty turn does.
func TestXMLRetry_RefusedWhenItsRequestIsOverTheLimit(t *testing.T) {
	sent := 0
	client := &MockClient{
		StreamFunc: func(context.Context, proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
			sent++
			return answerStream("x"), nil
		},
		ChatFunc: func(context.Context, proxy.ChatRequest) (*proxy.ChatResponse, error) {
			sent++
			return nil, errors.New("must not be called")
		},
	}
	var tools []proxy.Tool
	for _, name := range []string{"mcp__a__one", "mcp__a__two", "mcp__a__three", "mcp__a__four"} {
		tools = append(tools, fatTool(name, "p1", "p2", "p3", "p4", "p5", "p6", "p7", "p8", "p9", "p10", "p11", "p12"))
	}
	a := overflowAgent(client, tools)
	history := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", a.requestLimit()/2)}, {Role: proxy.UserRole, Content: "hi"}}
	saved := a.config.UseNativeTools
	a.config.UseNativeTools = false
	if xml := a.measureRequest(history, tools); !xml.over() {
		t.Fatalf("test setup: the XML request (%d) must be over the limit (%d)", xml.chars, xml.limit)
	}
	a.config.UseNativeTools = saved

	msg, err := a.handleEmptyStream(context.Background(), history, tools, tools, "", "")
	if err != nil || !isStuckPlaceholder(msg) {
		t.Fatalf("an XML retry over the limit must return the stuck signal, got %+v, %v", msg, err)
	}
	if sent != 0 {
		t.Fatalf("no request may be sent, %d were", sent)
	}
	if !a.config.UseNativeTools {
		t.Fatal("native tools must be restored")
	}

	// A cloud budget is a cost allowance, not a window: a cloud run still sends its XML retry.
	cloud := overflowAgent(client, tools)
	cloud.config.WorkloadClass = models.WorkloadCloud
	if !cloud.xmlRetryFits(history, tools) {
		t.Fatal("a cloud run's XML retry is never refused for size")
	}
}

// The server can still reject the XML retry (the character estimate was low). That request is never sent again, and its counts
// describe it, not the native request the run goes on with, so the rejection must not reach the shrinker: with a 69,837-character
// XML request and 5.7k characters of history the shrinker computed a negative target and ended the run with ErrPromptTooLarge.
func TestXMLRetryOverflow_NeverEndsTheRunAsPromptTooLarge(t *testing.T) {
	streams, chats := 0, 0
	client := &MockClient{
		StreamFunc: func(_ context.Context, req proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
			streams++
			switch {
			case streams == 1:
				return lengthCutStream(), nil
			case len(req.Tools) == 0: // the XML retry
				return nil, &providers.ContextOverflowError{PromptTokens: 17551, WindowTokens: 16384}
			default:
				return answerStream("The script is drafted."), nil
			}
		},
		ChatFunc: func(context.Context, proxy.ChatRequest) (*proxy.ChatResponse, error) {
			chats++
			return nil, &providers.ContextOverflowError{PromptTokens: 17551, WindowTokens: 16384}
		},
	}
	// One tool whose rendered manual makes the XML request about 69k characters, as in the recorded run.
	props := make([]string, 200)
	for i := range props {
		props[i] = "p" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	tools := []proxy.Tool{fatTool(models.ToolFileRead, "path"), fatTool("mcp__a__big", props...)}
	native := true
	// The budget is the one the character estimate believes (the server's window is smaller: that is how the retry overflows).
	a := NewAgent(client, &MockProvider{UseNative: &native, Tools: tools}, &MockEngine{Result: "ok"}, AgentOptions{
		WorkloadClass: models.WorkloadLocal, ContextBudget: 400000, MaxResponseTokens: 4096, MaxSteps: 6,
		UseNativeTools: &native, UsePrefill: true,
	})
	history := []proxy.Message{
		{Role: proxy.SystemRole, Content: strings.Repeat("s", 4500)},
		{Role: proxy.UserRole, Content: strings.Repeat("u", 1200)},
	}
	a.config.UseNativeTools = false
	if xml := a.measureRequest(history, tools).chars; xml < 60000 {
		t.Fatalf("test setup: the XML request should be about 69k characters, is %d", xml)
	}
	a.config.UseNativeTools = true
	reply, _, err := a.Execute(context.Background(), history)
	if errors.Is(err, models.ErrPromptTooLarge) {
		t.Fatalf("an XML retry the run will not resend must never end it as too large: %v", err)
	}
	if err != nil || !strings.Contains(reply, "drafted") {
		t.Fatalf("the run should go on with its native request and answer, got %q, %v", reply, err)
	}
	if chats != 0 {
		t.Fatalf("an overflow of the XML retry must not be re-sent non-streaming, %d chats", chats)
	}
}

// When the fixed part alone (system prompt and tool schemas) is over the limit, no sieve can make room: the run says so with
// ErrPromptTooLarge after the first empty length turn, not "stuck in reasoning loop" after three more turns of thinking.
func TestEmptyLengthTurn_FixedPartOverTheLimitEndsAsPromptTooLarge(t *testing.T) {
	streams := 0
	client := &MockClient{StreamFunc: func(context.Context, proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
		streams++
		return lengthCutStream(), nil
	}}
	tools := []proxy.Tool{fatTool(models.ToolFileRead, "path")}
	a := overflowAgent(client, tools)
	history := []proxy.Message{
		{Role: proxy.SystemRole, Content: strings.Repeat("s", a.requestLimit()+1000)},
		{Role: proxy.UserRole, Content: "build the script"},
	}
	_, _, err := a.Execute(context.Background(), history)
	if !errors.Is(err, models.ErrPromptTooLarge) {
		t.Fatalf("a fixed part over the limit must end as too large, got %v", err)
	}
	if streams != 1 {
		t.Fatalf("no further turn can help once the fixed part is over the limit, %d streams were sent", streams)
	}
}
