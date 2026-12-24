package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	// panelEvalThinking bounds a local model's thinking in tokens, as a chat does (a third of its answer: 1365 of 4096). Without it a local model behind the
	// service may think its whole answer away and say nothing. Leave it out for a cloud model, which may refuse the field.
	panelEvalThinking = "PANEL_EVAL_THINKING"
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
	for i := range offered {
		offered[i].Schema = wireSchema(t, offered[i].Schema)
	}
	if len(tools) == 0 { // the chat has a weather tool of its own
		offered = append(offered, stacksdk.DynamicTool{Name: coreWeatherTool, Description: "The weather at the owner's saved place: the next hours and days.", Schema: json.RawMessage(coreWeatherSchema)})
	}
	// A recorded tool of a server this test does not have would only answer that it is gone.
	tools = slices.DeleteFunc(tools, func(x evalTool) bool {
		return strings.HasPrefix(x.Function.Name, "mcp") || strings.HasPrefix(x.Function.Name, "source__")
	})
	offered = append(offered, askOwnerTool(t))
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

// panelEvalChat runs one chat until the wanted card is drafted. It returns how many drafts it took and the last refusal or answer.
func panelEvalChat(t *testing.T, url, request, card string) (ok bool, drafts int, last string) {
	t.Helper()
	end := evalChat(t, panelEvalStack(t), url, request, func(kind string) bool { return kind == card })
	return end.card.Kind == card, end.drafts, end.last
}

// evalEnd is how a chat ended: the card it stopped at (none when the model answered in words, was refused too often or ran out of turns), how many drafts it
// took, and the last refusal, or the answer when answered.
type evalEnd struct {
	words    string // the chat's own last words, when it ended without a card
	card     stacksdk.ToolCard
	drafts   int
	last     string
	answered bool
	asked    bool // it ended with the question tool
}

// evalChat runs one chat until a card done accepts is drafted, the model answers in words, or its drafts are refused too often.
func evalChat(t *testing.T, s *Stack, url, request string, done func(kind string) bool) (end evalEnd) {
	t.Helper()
	return evalChatWith(t, s, url, request, "", done)
}

// evalChatWith is evalChat with one more rule in the system text.
func evalChatWith(t *testing.T, s *Stack, url, request, rule string, done func(kind string) bool) (end evalEnd) {
	t.Helper()
	msgs, tools := panelEvalStart(t, s, request)
	if rule != "" {
		msgs[0].Content += "\n\n" + rule
	}
	refused := 0
	for range panelEvalTurns {
		m := panelEvalAsk(t, url, msgs, tools)
		msgs = append(msgs, m)
		if len(m.Calls) == 0 {
			end.answered, end.words, end.last = true, m.Content, "answered: "+panelsCut(m.Content, 400)
			return end
		}
		for _, c := range m.Calls {
			if repaired := evalRepaired(&c, tools); len(repaired) > 0 {
				t.Logf("repaired: %s", strings.Join(repaired, "; "))
			}
			if c.Function.Name == askOwnerName {
				asked, problem := evalAsked(c.Function.Arguments)
				t.Logf("%s %s\n   -> %s", c.Function.Name, c.Function.Arguments, problem)
				if problem == "" { // asking ends the turn
					end.answered, end.asked, end.words, end.last = true, true, asked, "asked: "+panelsCut(asked, 400)
					return end
				}
				quoted, _ := json.Marshal(map[string]string{"error": "INVALID ARGUMENTS: " + problem})
				msgs = append(msgs, evalMessage{Role: "tool", CallID: c.ID, Content: string(quoted)})
				continue
			}
			text, card := panelEvalRun(t, s, c)
			t.Logf("%s %s\n   -> %s", c.Function.Name, panelsCut(c.Function.Arguments, 900), panelsCut(text, 700))
			if isDraftTool(c.Function.Name) || c.Function.Name == ProposeScriptTool {
				end.drafts++
				end.last = panelsCut(text, 200)
				if done(card.Kind) {
					end.card = card
					if rule != "" { // what it tells the owner of the card is part of these cases
						quoted, _ := json.Marshal(text)
						msgs = append(msgs, evalMessage{Role: "tool", CallID: c.ID, Content: string(quoted)})
						end.words = panelEvalAsk(t, url, msgs, tools).Content
					}
					return end
				}
				if refused++; refused == panelEvalRefusals {
					end.last = "refused: " + end.last
					return end
				}
			} else {
				refused = 0
			}
			quoted, _ := json.Marshal(text)
			msgs = append(msgs, evalMessage{Role: "tool", CallID: c.ID, Content: string(quoted)})
		}
	}
	end.last = "out of turns: " + end.last
	return end
}

// wireSchema is a schema as the service sends it (models.OrderedSchema there): the required properties first and the rest as written, at every depth. An eval that
// sent the text as it stands here passed every time while the service, which then sorted the names, failed (conv_20261223201436). The backend's
// TestAgentTools_TheModelReadsTheToolRightAfterTheTitle holds the service to the same order.
func wireSchema(t *testing.T, raw json.RawMessage) json.RawMessage {
	t.Helper()
	var node map[string]json.RawMessage
	if json.Unmarshal(raw, &node) != nil || node == nil {
		return raw
	}
	if props, ok := node["properties"]; ok {
		var required []string
		_ = json.Unmarshal(node["required"], &required)
		var values map[string]json.RawMessage
		if json.Unmarshal(props, &values) == nil {
			var parts []string
			seen := map[string]bool{}
			for _, name := range append(required, writtenKeys(t, props)...) {
				if value, has := values[name]; has && !seen[name] {
					seen[name] = true
					parts = append(parts, fmt.Sprintf("%q:%s", name, wireSchema(t, value)))
				}
			}
			node["properties"] = json.RawMessage("{" + strings.Join(parts, ",") + "}")
		}
	}
	if items, ok := node["items"]; ok {
		node["items"] = wireSchema(t, items)
	}
	out, err := json.Marshal(node)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func writtenKeys(t *testing.T, object json.RawMessage) (keys []string) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(object))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	for dec.More() {
		key, err := dec.Token()
		var skip json.RawMessage
		if err != nil || dec.Decode(&skip) != nil {
			t.Fatal("not an object")
		}
		keys = append(keys, key.(string))
	}
	return keys
}

const askOwnerName = "ask_owner"

// askOwnerTool is the assistant's own question tool, as its manifest has it: every chat of a profile that may ask is offered it.
func askOwnerTool(t *testing.T) stacksdk.DynamicTool {
	t.Helper()
	raw, err := os.ReadFile("../../backend/internal/core/tools/manifests/system.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Runtime map[string]struct {
			Description string          `json:"description"`
			Parameters  json.RawMessage `json:"parameters"`
		} `json:"runtime"`
	}
	if err := json.Unmarshal(raw, &m); err != nil || m.Runtime[askOwnerName].Description == "" {
		t.Fatalf("the manifest has no %s: %v", askOwnerName, err)
	}
	return stacksdk.DynamicTool{Name: askOwnerName, Description: m.Runtime[askOwnerName].Description, Schema: m.Runtime[askOwnerName].Parameters}
}

// evalAsked is the question as the owner reads it, or what the agent loop would refuse it for (the counts; its own tests cover the rest).
func evalAsked(raw string) (asked, problem string) {
	var q struct {
		Question string   `json:"question"`
		Choices  []string `json:"choices"`
	}
	if err := json.Unmarshal([]byte(raw), &q); err != nil {
		return "", "question is one text and choices is a list of short texts"
	}
	if q.Question == "" || len(q.Choices) < 2 || len(q.Choices) > 6 {
		return "", "give a question and 2 to 6 choices"
	}
	return q.Question + "\n- " + strings.Join(q.Choices, "\n- "), ""
}

// evalRepaired repairs a call against its tool's schema, as the agent loop does before a tool runs (ADR-0173), and says what it repaired.
func evalRepaired(c *evalCall, tools []evalTool) (repaired []string) {
	at := slices.IndexFunc(tools, func(x evalTool) bool { return x.Function.Name == c.Function.Name })
	if at < 0 {
		return nil
	}
	args, repaired := stacksdk.RepairArgs(json.RawMessage(c.Function.Arguments), tools[at].Function.Parameters)
	c.Function.Arguments = string(args)
	return repaired
}

// panelEvalRun answers one call: the weather as the chat's own tool answers it, the stack's tools as they are, and any other in one sentence.
func panelEvalRun(t *testing.T, s *Stack, c evalCall) (text string, card stacksdk.ToolCard) {
	run := s.CallDynamic
	if c.Function.Name == coreWeatherTool {
		run = func(ctx context.Context, name string, args json.RawMessage) (stacksdk.ToolResult, error) {
			return s.callTool(ctx, name, args, callHow{})
		}
	}
	res, err := run(t.Context(), c.Function.Name, json.RawMessage(c.Function.Arguments))
	if err != nil {
		return "This tool has nothing to say here.", stacksdk.ToolCard{}
	}
	return res.Text, res.Card
}

func panelEvalAsk(t *testing.T, url string, msgs []evalMessage, tools []evalTool) evalMessage {
	t.Helper()
	ask := map[string]any{"model": "m", "messages": msgs, "tools": tools, "max_tokens": 4096, "temperature": 0.1}
	if model := os.Getenv(panelEvalModel); model != "" {
		ask["model"] = model
	} else {
		ask["thinking_budget_tokens"] = 1365 // llama-server's own field: a cloud model may refuse it
	}
	if n, err := strconv.Atoi(os.Getenv(panelEvalThinking)); err == nil {
		ask["thinking_budget_tokens"] = n
	}
	body, err := json.Marshal(ask)
	if err != nil {
		t.Fatal(err)
	}
	resp := panelEvalPost(t, url+"/v1/chat/completions", body)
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

// panelEvalPatience is how long a request waits for a model that the service is loading, or that another job is using.
const panelEvalPatience = 10 * time.Minute

// panelEvalPost sends one request, and again while the service answers that the model is loading (202) or busy (429, 503).
func panelEvalPost(t *testing.T, url string, body []byte) *http.Response {
	t.Helper()
	for until := time.Now().Add(panelEvalPatience); ; {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, bytes.NewReader(body))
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
		waits := resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable
		if !waits || time.Now().After(until) {
			return resp
		}
		_ = resp.Body.Close()
		secs, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		time.Sleep(time.Duration(min(max(secs, 1), 15)) * time.Second)
	}
}

func TestPanelEval_WaitsForAModelThatIsLoading(t *testing.T) {
	asked := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if asked++; asked == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusAccepted)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ready"}}]}`))
	}))
	t.Cleanup(ts.Close)
	if m := panelEvalAsk(t, ts.URL, []evalMessage{{Role: "user", Content: "x"}}, nil); m.Content != "ready" || asked != 2 {
		t.Fatalf("asked %d times, got %+v", asked, m)
	}
}
