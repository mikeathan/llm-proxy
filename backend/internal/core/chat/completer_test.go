package chat

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/proxy"
)

// replyClient answers every Chat with one fixed message; the rest of the client interface is never used by the completer.
type replyClient struct {
	proxy.Client
	content string
	field   string
	got     *proxy.ChatRequest
}

func (c replyClient) Chat(_ context.Context, req proxy.ChatRequest) (*proxy.ChatResponse, error) {
	if c.got != nil {
		*c.got = req
	}
	return &proxy.ChatResponse{Choices: []proxy.Choice{{Message: proxy.Message{Content: c.content}}}}, nil
}

func (c replyClient) ReasoningField() string { return c.field }

// A one-shot question needs no thinking, and a local thinking model would otherwise spend the whole allowance on it and return nothing.
func TestCompleter_LocalModelDoesNotThink(t *testing.T) {
	for _, tc := range []struct {
		name, field string
		wantOff     bool
	}{
		{"local llama.cpp client", proxy.ReasoningFieldThinkTokens, true},
		{"cloud client", proxy.ReasoningFieldBudget, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got proxy.ChatRequest
			c := Completer{Client: replyClient{content: "[]", field: tc.field, got: &got}, Model: "m", MaxTokens: 100, Temperature: 0.2}
			if _, err := c.Complete(context.Background(), "sys", "user"); err != nil {
				t.Fatalf("Complete: %v", err)
			}
			off := got.ChatTemplateKwargs != nil && got.ChatTemplateKwargs.EnableThinking != nil && !*got.ChatTemplateKwargs.EnableThinking
			if off != tc.wantOff {
				t.Errorf("thinking disabled = %v, want %v (request %+v)", off, tc.wantOff, got)
			}
			if got.ThinkingOff != tc.wantOff {
				t.Errorf("explicit zero thinking budget = %v, want %v", got.ThinkingOff, tc.wantOff)
			}
			if got.MaxTokens != 100 || got.Temperature != 0.2 || len(got.Tools) != 0 {
				t.Errorf("request = %+v, want the caller's limits and no tools", got)
			}
		})
	}
}

// A thinking model can spend the whole token allowance reasoning and return no answer; that is a failure, not an empty answer.
func TestCompleter_EmptyAnswerIsAnError(t *testing.T) {
	c := Completer{Client: replyClient{field: proxy.ReasoningFieldBudget}, Model: "m"}
	if _, err := c.Complete(context.Background(), "sys", "user"); !errors.Is(err, errNoAnswer) {
		t.Fatalf("err = %v, want errNoAnswer", err)
	}
	c.Client = replyClient{content: "[]", field: proxy.ReasoningFieldBudget}
	if out, err := c.Complete(context.Background(), "sys", "user"); err != nil || out != "[]" {
		t.Errorf("a real answer must pass through, got %q, %v", out, err)
	}
}

// An empty answer that stopped on the token limit is the model thinking its whole allowance away, which the owner can fix; any other empty answer is not.
type lengthClient struct{ replyClient }

func (lengthClient) Chat(context.Context, proxy.ChatRequest) (*proxy.ChatResponse, error) {
	return &proxy.ChatResponse{Choices: []proxy.Choice{{FinishReason: "length"}}}, nil
}

func TestCompleter_EmptyAnswerOnTheTokenLimitIsOutOfRoom(t *testing.T) {
	c := Completer{Client: lengthClient{}, Model: "m"}
	if _, err := c.Complete(context.Background(), "sys", "user"); !errors.Is(err, ErrOutOfRoom) {
		t.Fatalf("err = %v, want ErrOutOfRoom", err)
	}
}

// A cut-off answer is returned as it came unless the caller needs a whole one.
func TestCompleter_CutOffAnswerIsRejectedOnlyWhenAsked(t *testing.T) {
	cut := cutClient{}
	if out, err := (Completer{Client: cut, Model: "m"}).Complete(context.Background(), "s", "u"); err != nil || out != `{"a":` {
		t.Errorf("default: got %q, %v", out, err)
	}
	if _, err := (Completer{Client: cut, Model: "m", RejectCutOff: true}).Complete(context.Background(), "s", "u"); !errors.Is(err, ErrCutOff) {
		t.Errorf("RejectCutOff: err = %v, want ErrCutOff", err)
	}
}

type cutClient struct{ replyClient }

func (cutClient) Chat(context.Context, proxy.ChatRequest) (*proxy.ChatResponse, error) {
	return &proxy.ChatResponse{Choices: []proxy.Choice{{FinishReason: "length", Message: proxy.Message{Content: `{"a":`}}}}, nil
}

// streamClient answers every Stream with the given chunks; Chat must never be used on a streamed question.
type streamClient struct {
	proxy.Client
	chunks []*proxy.ChatResponse
}

func (c streamClient) Stream(_ context.Context, _ proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
	ch := make(chan *proxy.ChatResponse, len(c.chunks))
	for _, k := range c.chunks {
		ch <- k
	}
	close(ch)
	return ch, nil
}

func (c streamClient) ReasoningField() string { return proxy.ReasoningFieldBudget }

func delta(text, finish string) *proxy.ChatResponse {
	return &proxy.ChatResponse{Choices: []proxy.Choice{{Delta: proxy.Message{Content: text}, FinishReason: finish}}}
}

// A streamed question gets response headers at once, so a cloud gateway's header timeout cannot cut off a model that thinks for a minute.
func TestCompleter_StreamJoinsTheAnswer(t *testing.T) {
	c := Completer{Client: streamClient{chunks: []*proxy.ChatResponse{delta("[1,", ""), delta("2]", "stop")}}, Model: "m", Stream: true}
	got, err := c.Complete(context.Background(), "sys", "user")
	if err != nil || got != "[1,2]" {
		t.Fatalf("Complete = %q, %v; want [1,2]", got, err)
	}
}

// A streamed call reports how many characters are written as thinking and as answer, counts only, so a slow model can be seen working.
func TestCompleter_StreamReportsCounts(t *testing.T) {
	think := &proxy.ChatResponse{Choices: []proxy.Choice{{Delta: proxy.Message{ReasoningContent: "hmm"}}}}
	var seen [][2]int
	c := Completer{Client: streamClient{chunks: []*proxy.ChatResponse{think, delta("[1,", ""), delta("2]", "stop")}}, Model: "m", Stream: true,
		Progress: func(reasoning, answer int) { seen = append(seen, [2]int{reasoning, answer}) }}
	if _, err := c.Complete(context.Background(), "sys", "user"); err != nil {
		t.Fatal(err)
	}
	want := [][2]int{{3, 0}, {3, 3}, {3, 5}}
	if len(seen) != len(want) || seen[0] != want[0] || seen[1] != want[1] || seen[2] != want[2] {
		t.Fatalf("progress = %v, want %v", seen, want)
	}
}

// A stream that ends with no finish reason was broken off (a timeout or a dropped connection): its text is not whole and is never returned.
func TestCompleter_StreamBrokenOffIsCutOff(t *testing.T) {
	c := Completer{Client: streamClient{chunks: []*proxy.ChatResponse{delta("[1,", "")}}, Model: "m", Stream: true}
	if _, err := c.Complete(context.Background(), "sys", "user"); !errors.Is(err, ErrCutOff) {
		t.Fatalf("err = %v, want ErrCutOff", err)
	}
}

func TestCompleter_StreamSpentOnThinkingIsOutOfRoom(t *testing.T) {
	c := Completer{Client: streamClient{chunks: []*proxy.ChatResponse{delta("", "length")}}, Model: "m", Stream: true}
	if _, err := c.Complete(context.Background(), "sys", "user"); !errors.Is(err, ErrOutOfRoom) {
		t.Fatalf("err = %v, want ErrOutOfRoom", err)
	}
}

// A caller that needs JSON asks for it: a local server then constrains the answer to JSON, which a model that would otherwise write prose
// (LFM2.5 on the newsroom analysis: 6,000 characters of explanation, no JSON) or think for minutes answers in a few seconds. A cloud client is not
// sent the field: its gateways differ on it and its models follow the instruction.
func TestCompleter_JSONModeIsAskedOnlyOfALocalServer(t *testing.T) {
	for _, tc := range []struct {
		name, field string
		json, want  bool
	}{
		{"local, wanted", proxy.ReasoningFieldThinkTokens, true, true},
		{"local, not wanted", proxy.ReasoningFieldThinkTokens, false, false},
		{"cloud, wanted", proxy.ReasoningFieldBudget, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got proxy.ChatRequest
			c := Completer{Client: replyClient{content: "{}", field: tc.field, got: &got}, Model: "m", MaxTokens: 100, JSON: tc.json}
			if _, err := c.Complete(context.Background(), "sys", "user"); err != nil {
				t.Fatalf("Complete: %v", err)
			}
			if has := got.ResponseFormat != nil && got.ResponseFormat.Type == "json_object"; has != tc.want {
				t.Errorf("json_object response format = %v, want %v", has, tc.want)
			}
		})
	}
}

// holdingClient streams its chunks and then stays silent until the caller gives up, as a model that keeps writing past the time limit does.
type holdingClient struct {
	proxy.Client
	chunks []*proxy.ChatResponse
}

func (c holdingClient) Stream(ctx context.Context, _ proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
	ch := make(chan *proxy.ChatResponse, len(c.chunks))
	for _, k := range c.chunks {
		ch <- k
	}
	go func() { <-ctx.Done(); close(ch) }()
	return ch, nil
}

func (c holdingClient) ReasoningField() string { return proxy.ReasoningFieldBudget }

// A call that runs out of time says how much of what it wrote was an answer and how much was thinking, so the journal can tell a model that is
// slow from one that never stops writing, and a runaway of thinking from a runaway of JSON. The cause stays the deadline.
func TestCompleter_TimedOutStreamReportsWhatItWrote(t *testing.T) {
	thought := &proxy.ChatResponse{Choices: []proxy.Choice{{Delta: proxy.Message{ReasoningContent: "hmmmm"}}}}
	c := Completer{Client: holdingClient{chunks: []*proxy.ChatResponse{delta("abc", ""), thought}}, Model: "m", Stream: true}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := c.Complete(ctx, "sys", "user")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the deadline as the cause", err)
	}
	var u *UnfinishedError
	if !errors.As(err, &u) || u.Answer != "abc" || u.ReasoningChars != 5 {
		t.Fatalf("err = %#v, want an UnfinishedError with the answer so far and 5 reasoning characters", err)
	}
}

// Every way an answer can end unfinished keeps what was written, so a caller can use the part that is whole.
func TestCompleter_AnUnfinishedAnswerKeepsItsText(t *testing.T) {
	for name, tc := range map[string]struct {
		chunks []*proxy.ChatResponse
		want   error
	}{
		"cut off at the token limit": {[]*proxy.ChatResponse{delta("half", "length")}, ErrCutOff},
		"connection closed":          {[]*proxy.ChatResponse{delta("half", "")}, ErrBrokenOff},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Completer{Client: streamClient{chunks: tc.chunks}, Model: "m", Stream: true, RejectCutOff: true}.Complete(context.Background(), "sys", "user")
			var u *UnfinishedError
			if !errors.Is(err, tc.want) || !errors.As(err, &u) || u.Answer != "half" {
				t.Fatalf("err = %#v, want %v with the text", err, tc.want)
			}
		})
	}
}

// An answer that reached the token limit is not a broken connection: the two are put right in different ways.
func TestCompleter_ACutOffAnswerIsNotBrokenOff(t *testing.T) {
	_, err := Completer{Client: streamClient{chunks: []*proxy.ChatResponse{delta("half", "length")}}, Model: "m", Stream: true, RejectCutOff: true}.Complete(context.Background(), "s", "u")
	if errors.Is(err, ErrBrokenOff) {
		t.Fatalf("err = %v", err)
	}
}

// A watched answer can be ended by its reader; the model's stream is stopped, and the reader's own error and the text come back.
func TestCompleter_AWatcherEndsTheAnswer(t *testing.T) {
	enough := errors.New("enough")
	long := strings.Repeat("x", watchStep)
	stopped := make(chan struct{})
	c := Completer{Client: endlessClient{text: long, stopped: stopped}, Model: "m", Stream: true, Watch: func(answer string) error {
		if len(answer) >= 3*watchStep {
			return enough
		}
		return nil
	}}
	_, err := c.Complete(context.Background(), "sys", "user")
	var u *UnfinishedError
	if !errors.Is(err, enough) || !errors.As(err, &u) || len(u.Answer) != 3*watchStep {
		t.Fatalf("err = %v", err)
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("the model's stream was left running")
	}
}

// endlessClient writes the same text until its caller stops it.
type endlessClient struct {
	proxy.Client
	text    string
	stopped chan struct{}
}

func (c endlessClient) Stream(ctx context.Context, _ proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
	ch := make(chan *proxy.ChatResponse)
	go func() {
		defer close(c.stopped)
		defer close(ch)
		for {
			select {
			case ch <- delta(c.text, ""):
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

func (c endlessClient) ReasoningField() string { return proxy.ReasoningFieldBudget }

// cappedClient refuses a request for more than its model may write, as a provider does.
type cappedClient struct {
	streamClient
	most  int
	asked *[]int
}

func (c cappedClient) Stream(ctx context.Context, req proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
	*c.asked = append(*c.asked, req.MaxTokens)
	if req.MaxTokens > c.most {
		return nil, &providers.OutputCapError{Requested: req.MaxTokens, Available: c.most}
	}
	return c.streamClient.Stream(ctx, req)
}

// The Lab asks for far more room than many models may write: the refusal names the most, and that is asked for once.
func TestCompleter_ARefusedLimitIsLoweredOnce(t *testing.T) {
	for _, tc := range []struct {
		name  string
		most  int
		asked []int
		fails bool
	}{
		{"takes less", 64000, []int{131072, 64000}, false},
		{"takes it", 200000, []int{131072}, false},
		{"takes next to nothing", 10, []int{131072}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked []int
			c := Completer{Client: cappedClient{streamClient: streamClient{chunks: []*proxy.ChatResponse{delta("ok", "stop")}}, most: tc.most, asked: &asked}, Model: "m", MaxTokens: 131072, Stream: true}
			_, err := c.Complete(context.Background(), "s", "u")
			if (err != nil) != tc.fails || !slices.Equal(asked, tc.asked) {
				t.Errorf("asked %v, err %v; want %v, fails %v", asked, err, tc.asked, tc.fails)
			}
		})
	}
}

// What a call took is told as the provider counted it: many send the count in a last chunk that holds no choice, and a call that is ended still tells what came.
func TestCompleter_TellsWhatTheProviderCounted(t *testing.T) {
	count := &proxy.ChatResponse{Usage: &proxy.TokenUsage{PromptTokens: 900, CompletionTokens: 40}}
	for name, tc := range map[string]struct {
		chunks []*proxy.ChatResponse
		watch  func(string) error
		want   []proxy.TokenUsage
	}{
		"in a chunk of its own": {chunks: []*proxy.ChatResponse{delta("[1]", "stop"), count}, want: []proxy.TokenUsage{*count.Usage}},
		"not at all":            {chunks: []*proxy.ChatResponse{delta("[1]", "stop")}},
		"as zeros":              {chunks: []*proxy.ChatResponse{delta("[1]", "stop"), {Usage: &proxy.TokenUsage{}}}},
		"before it was ended": {chunks: []*proxy.ChatResponse{count, delta(strings.Repeat("a", 2*watchStep), "")}, watch: func(string) error { return errors.New("enough") },
			want: []proxy.TokenUsage{*count.Usage}},
	} {
		var got []proxy.TokenUsage
		c := Completer{Client: streamClient{chunks: tc.chunks}, Model: "m", Stream: true, Watch: tc.watch, Used: func(u proxy.TokenUsage) { got = append(got, u) }}
		if _, err := c.Complete(context.Background(), "sys", "user"); (err != nil) != (tc.watch != nil) {
			t.Errorf("%s: %v", name, err)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: told %v, want %v", name, got, tc.want)
		}
	}
}

// A model that only thinks is ended at the most it may think; one that has begun to answer is left alone.
func TestCompleter_EndsThinkingThatGoesOnTooLong(t *testing.T) {
	think := &proxy.ChatResponse{Choices: []proxy.Choice{{Delta: proxy.Message{ReasoningContent: strings.Repeat("a", 60)}}}}
	c := Completer{Client: streamClient{chunks: []*proxy.ChatResponse{think, think, delta("[1]", "stop")}}, Model: "m", Stream: true, MaxThinking: 100}
	var unfinished *UnfinishedError
	if _, err := c.Complete(context.Background(), "sys", "user"); !errors.Is(err, ErrOutOfRoom) || !errors.As(err, &unfinished) || unfinished.ReasoningChars != 120 {
		t.Errorf("err = %v, %+v", err, unfinished)
	}
	c.Client = streamClient{chunks: []*proxy.ChatResponse{think, delta("[1", ""), think, delta("]", "stop")}}
	if got, err := c.Complete(context.Background(), "sys", "user"); err != nil || got != "[1]" {
		t.Errorf("an answer under way: %q, %v", got, err)
	}
}
