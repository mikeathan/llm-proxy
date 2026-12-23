package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// TestPanelEval asks a real model for panels and a board, with the tools and the refusals of this code, and counts what comes of it. Run it by hand after a
// change of a drafting tool's schema, description or refusals: a refusal checked only by replaying one chat's calls was wrong twice (conv_20261223134018,
// conv_20261223150830), because the model's next call is never the recorded one.
//
//	PANEL_EVAL_URL=http://127.0.0.1:<port> PANEL_EVAL_RUNS=3 go test . -run TestPanelEval -v -timeout 60m   (in stacks/agents)
//
// PANEL_EVAL_REQUEST names a file with one recorded chat request ({"messages": …, "tools": …}, from GET /admin/api/recordings/content/<id>), so the model has the
// system prompt and the other tools of a real chat; without it the model gets a short prompt and only the stack's tools. PANEL_EVAL_ONLY runs one case.
//
// Through the running service any of its models can be asked: PANEL_EVAL_URL=http://localhost:4001 PANEL_EVAL_MODEL=<id of GET /v1/models>
// PANEL_EVAL_TOKEN=<the service's token>. Leave PANEL_EVAL_REQUEST out for a cloud model: a recorded chat holds the owner's own text.
const (
	panelEvalURL     = "PANEL_EVAL_URL"
	panelEvalRuns    = "PANEL_EVAL_RUNS"
	panelEvalRequest = "PANEL_EVAL_REQUEST"
	panelEvalOnly    = "PANEL_EVAL_ONLY"
	panelEvalModel   = "PANEL_EVAL_MODEL"
	panelEvalToken   = "PANEL_EVAL_TOKEN" //nolint:gosec // the name of a variable
	// panelEvalTurns and panelEvalRefusals are where a chat gives up too: the turns of a run, and the failures in a row that stop a tool (ADR-0170).
	panelEvalTurns    = 10
	panelEvalRefusals = 3
)

var panelEvalCases = []struct{ id, request, card string }{
	{"weather", "Make a dashboard panel with today's weather", PanelCardKind}, // the menu's own example; failed in both chats named above
	{"machine", "Make a dashboard panel that shows this computer's CPU and memory", PanelCardKind},
	{"source", "Make a dashboard panel from Jellyfin that shows how many films, series and episodes I have", PanelCardKind},
	{"board", "Make a dashboard board with today's weather and this computer's CPU and memory", BoardCardKind},
}

type evalCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type evalMessage struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	Reasoning string     `json:"reasoning_content,omitempty"`
	Calls     []evalCall `json:"tool_calls,omitempty"`
	CallID    string     `json:"tool_call_id,omitempty"`
}

type evalTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
}

func TestPanelEval(t *testing.T) {
	url := os.Getenv(panelEvalURL)
	if url == "" {
		t.Skip("set " + panelEvalURL + " to run a real model")
	}
	runs, _ := strconv.Atoi(os.Getenv(panelEvalRuns))
	runs = max(runs, 1)
	for _, c := range panelEvalCases {
		if only := os.Getenv(panelEvalOnly); only != "" && only != c.id {
			continue
		}
		good := 0
		for run := range runs {
			start := time.Now()
			ok, drafts, last := panelEvalChat(t, url, c.request, c.card)
			if ok {
				good++
			}
			fmt.Printf("EVAL %s run %d: card=%v drafts=%d in %d s. %s\n", c.id, run+1, ok, drafts, int(time.Since(start).Seconds()), last)
		}
		fmt.Printf("EVAL %s: %d of %d\n", c.id, good, runs)
	}
}

// panelEvalStack is a stack with the weather, this computer and one source to read.
func panelEvalStack(t *testing.T) *Stack {
	t.Helper()
	ts, _ := jsonServer(t, `{"MovieCount":812,"SeriesCount":96,"EpisodeCount":4410}`)
	h := newMCPHost().host()
	view := sunnyView()
	for i := range 10 {
		view.Hours = append(view.Hours, stacksdk.WeatherHour{Time: fmt.Sprintf("2026-12-05T%02d:00:00Z", 16+i%8), Condition: "cloudy", HasTemperature: true, Temperature: 9 + float64(i)/2, HasRainChance: true, RainChance: float64(i * 4)})
	}
	h.Weather = &fakeWeather{view: view}
	h.Machine = &fakeMachine{view: diskView(61)}
	s := New()
	if err := s.Start(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	call(t, s, http.MethodPost, RouteSources, `{"name":"jellyfin","about":"the media server's library","url":"`+ts.URL+`","reads":[{"name":"counts","path":"/Items/Counts","about":"how many films, series and episodes"}]}`)
	return s
}

// panelEvalStart is the chat's first messages and its tools: the recorded ones where a file is named, with every tool of the stack as this code has it.
func panelEvalStart(t *testing.T, s *Stack, request string) ([]evalMessage, []evalTool) {
	t.Helper()
	msgs := []evalMessage{{Role: "system", Content: "You are a helpful assistant with tools. Do what the user asks with them, then say in one sentence what you did."}}
	var tools []evalTool
	if path := os.Getenv(panelEvalRequest); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var rec struct {
			Messages []evalMessage `json:"messages"`
			Tools    []evalTool    `json:"tools"`
		}
		if err := json.Unmarshal(raw, &rec); err != nil {
			t.Fatal(err)
		}
		msgs, tools = rec.Messages[:1], rec.Tools
	}
	offered, err := s.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) == 0 { // the chat has a weather tool of its own
		offered = append(offered, stacksdk.DynamicTool{Name: coreWeatherTool, Description: "The weather at the owner's saved place: the next hours and days.", Schema: json.RawMessage(coreWeatherSchema)})
	}
	// A recorded tool of a server this test does not have would only answer that it is gone.
	tools = slices.DeleteFunc(tools, func(x evalTool) bool {
		return strings.HasPrefix(x.Function.Name, "mcp") || strings.HasPrefix(x.Function.Name, "source__")
	})
	for _, d := range offered {
		var e evalTool
		e.Type, e.Function.Name, e.Function.Description, e.Function.Parameters = "function", d.Name, d.Description, d.Schema
		at := slices.IndexFunc(tools, func(x evalTool) bool { return x.Function.Name == d.Name })
		switch {
		case at < 0:
			tools = append(tools, e)
		case d.Name == ProposePanelTool || d.Name == ProposeBoardTool: // the others stay the stubs a small window sent
			tools[at] = e
		}
	}
	return append(msgs, evalMessage{Role: "user", Content: request}), tools
}

// panelEvalChat runs one chat until a card is drafted, the model answers in words, or it is refused too often. It returns how many drafts it took and the
// last refusal or answer.
func panelEvalChat(t *testing.T, url, request, card string) (ok bool, drafts int, last string) {
	s := panelEvalStack(t)
	msgs, tools := panelEvalStart(t, s, request)
	refused := 0
	for range panelEvalTurns {
		m := panelEvalAsk(t, url, msgs, tools)
		msgs = append(msgs, m)
		if len(m.Calls) == 0 {
			return false, drafts, "answered: " + panelsCut(m.Content, 200)
		}
		for _, c := range m.Calls {
			text, kind := panelEvalRun(t, s, c)
			draft := c.Function.Name == ProposePanelTool || c.Function.Name == ProposeBoardTool
			t.Logf("%s %s\n   -> %s", c.Function.Name, panelsCut(c.Function.Arguments, 900), panelsCut(text, 700))
			if draft {
				drafts++
				last = panelsCut(text, 200)
				if kind == card {
					return true, drafts, last
				}
				if refused++; refused == panelEvalRefusals {
					return false, drafts, "refused: " + last
				}
			} else {
				refused = 0
			}
			quoted, _ := json.Marshal(text)
			msgs = append(msgs, evalMessage{Role: "tool", CallID: c.ID, Content: string(quoted)})
		}
	}
	return false, drafts, "out of turns: " + last
}

// panelEvalRun answers one call: the weather as the chat's own tool answers it, the stack's tools as they are, and any other in one sentence.
func panelEvalRun(t *testing.T, s *Stack, c evalCall) (text, card string) {
	run := s.CallDynamic
	if c.Function.Name == coreWeatherTool {
		run = func(ctx context.Context, name string, args json.RawMessage) (stacksdk.ToolResult, error) {
			return s.callTool(ctx, name, args, callHow{})
		}
	}
	res, err := run(t.Context(), c.Function.Name, json.RawMessage(c.Function.Arguments))
	if err != nil {
		return "This tool has nothing to say here.", ""
	}
	return res.Text, res.Card.Kind
}

func panelEvalAsk(t *testing.T, url string, msgs []evalMessage, tools []evalTool) evalMessage {
	t.Helper()
	ask := map[string]any{"model": "m", "messages": msgs, "tools": tools, "max_tokens": 4096, "temperature": 0.1}
	if model := os.Getenv(panelEvalModel); model != "" {
		ask["model"] = model
	} else {
		ask["thinking_budget_tokens"] = 1365 // llama-server's own field: a cloud model may refuse it
	}
	body, err := json.Marshal(ask)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token := os.Getenv(panelEvalToken); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req) //nolint:gosec // a server the person running the eval names
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Choices []struct {
			Message evalMessage `json:"message"`
		} `json:"choices"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || len(out.Choices) == 0 {
		t.Fatalf("status %d: %v %s", resp.StatusCode, err, out.Error)
	}
	return out.Choices[0].Message
}
