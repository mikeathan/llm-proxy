package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/scriptbuild"
	"llm-proxy/internal/testing/mocks"
	"llm-proxy/models"
)

// modelServer is a model server that writes each scripted reply in turn, as a real one streams it, and records what it was asked.
type modelServer struct {
	mu      sync.Mutex
	replies []modelReply
	asked   []proxy.ChatRequest
	gone    chan struct{}
}

// modelReply is one reply: its text, then for ever `loop` when set, then the finish reason ("" closes the connection without one), or an HTTP status.
type modelReply struct {
	status             int
	text, loop, finish string
	// used is the count sent after the finish, in a chunk without choices as many providers do.
	used *models.TokenUsage
}

func (m *modelServer) next(req proxy.ChatRequest) modelReply {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = append(m.asked, req)
	if len(m.asked) > len(m.replies) {
		return modelReply{status: http.StatusTeapot}
	}
	return m.replies[len(m.asked)-1]
}

func (m *modelServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req proxy.ChatRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	reply := m.next(req)
	if reply.status != 0 {
		w.WriteHeader(reply.status)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(text, finish string) {
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": text}, "finish_reason": finish}}})
		fmt.Fprintf(w, "data: %s\n\n", b)
		w.(http.Flusher).Flush()
	}
	for text := reply.text; text != ""; {
		n := min(len(text), 200)
		send(text[:n], "")
		text = text[n:]
	}
	for reply.loop != "" {
		if r.Context().Err() != nil {
			m.gone <- struct{}{}
			return
		}
		send(reply.loop, "")
	}
	if reply.finish != "" {
		send("", reply.finish)
		if reply.used != nil {
			b, _ := json.Marshal(map[string]any{"choices": []any{}, "usage": reply.used})
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}
}

type oneClient struct{ client proxy.Client }

func (o oneClient) GetClient(context.Context) (proxy.Client, error) { return o.client, nil }
func (o oneClient) GetClientForModel(context.Context, string) (proxy.Client, error) {
	return o.client, nil
}

// buildOver runs a widget build through the app's own model call, the real client and a model server that gives these replies.
func buildOver(t *testing.T, replies ...modelReply) (scriptbuild.View, *modelServer) {
	t.Helper()
	m := &modelServer{replies: replies, gone: make(chan struct{}, len(replies))}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	s := &AppServices{
		AppCtx:         &AppContext{},
		clientProvider: oneClient{proxy.NewLLMClientForLocal(srv.URL, "m", srv.Client(), nil)},
		Runtime:        &mocks.MockManager{ListModelsFunc: func() []models.ModelConfig { return []models.ModelConfig{{Name: "m"}} }},
	}
	builds := scriptbuild.New(scriptbuild.Config{Ask: s.scriptBuildAsk})
	t.Cleanup(builds.Close)
	id, err := builds.StartWith(scriptbuild.Request{Kind: scriptbuild.KindWidget, Text: "a globe", Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if v, _ := builds.Get(id); v.State == scriptbuild.StateReady || v.State == scriptbuild.StateFailed {
			return v, m
		}
	}
	t.Fatal("the build never ended")
	return scriptbuild.View{}, nil
}

const globe = "<canvas id=\"g\"></canvas>\n<script>\nlet turn = 0\n</script>"

func inFence(code string) string { return "```html\n" + code + "\n```\n" }

// The ways models of every kind were seen to end a reply badly, each through the whole path from the socket to the build.
func TestScriptBuild_SurvivesHowModelsReallyReply(t *testing.T) {
	good := modelReply{text: inFence(globe), finish: "stop"}
	var essay strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&essay, "Step %d explains one more thing about the globe.\n", i)
	}
	for name, tc := range map[string]struct {
		replies []modelReply
		failure scriptbuild.Failure
		asks    int
	}{
		"as asked":                           {[]modelReply{good}, "", 1},
		"a loop that never closes":           {[]modelReply{{text: "```html\n<p>", loop: "<br>\n<br>\n"}, good}, "", 2},
		"the widget, then for ever":          {[]modelReply{{text: inFence(globe) + essay.String(), finish: "stop"}}, "", 1},
		"cut off at the limit":               {[]modelReply{{text: "```html\n<canvas>", finish: "length"}, good}, "", 2},
		"cut off after the widget":           {[]modelReply{{text: inFence(globe) + "It wo", finish: "length"}}, "", 1},
		"the last fence forgotten":           {[]modelReply{{text: "```html\n" + globe, finish: "stop"}}, "", 1},
		"drafts before the thinking ends":    {[]modelReply{{text: "I try ```\n" + inFence("<b>draft</b>") + "</think>\n" + inFence(globe), finish: "stop"}}, "", 1},
		"the connection drops":               {[]modelReply{{text: "```html\n<canv"}, good}, "", 2},
		"a loop with no fence at all":        {[]modelReply{{text: "<p>", loop: "<br>\n"}, good}, "", 2},
		"cut off with no fence":              {[]modelReply{{text: "<canvas id=\"g\">", finish: "length"}, good}, "", 2},
		"a snippet, then cut off":            {[]modelReply{{text: "A box:\n" + inFence("<div></div>") + "All of it:\n```html\n" + essay.String()[:10<<10], finish: "length"}, good}, "", 2},
		"a snippet, then a long widget":      {[]modelReply{{text: "A box:\n" + inFence("<div></div>") + "All of it:\n" + inFence("<!-- "+essay.String()[:20<<10]+" -->\n"+globe), finish: "stop"}}, "long", 1},
		"three languages, cut in the last":   {[]modelReply{{text: inFence("<b id=\"n\"></b>") + "```css\nb{}\n```\n```js\nlet a", finish: "length"}, good}, "", 2},
		"a draft, long thinking, the answer": {[]modelReply{{text: inFence("<b>draft</b>") + essay.String()[:25<<10] + "</think>\n" + inFence(globe), finish: "stop"}}, "", 1},
		"prose alone":                        {[]modelReply{{text: "Gladly!", finish: "stop"}, good}, "", 2},
		"nothing at all":                     {[]modelReply{{finish: "stop"}, good}, "", 2},
		"loops twice":                        {[]modelReply{{text: "```html\n", loop: "<br>\n"}, {text: "```html\n", loop: "<hr>\n"}}, scriptbuild.FailureUnfinished, 2},
		"a refused key":                      {[]modelReply{{status: 401}}, scriptbuild.FailureRefused, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v, m := buildOver(t, tc.replies...)
			long := tc.failure == "long"
			if long {
				tc.failure = ""
			}
			if v.Failure != tc.failure || tc.failure == "" && !long && v.Code != globe+"\n" || long && !strings.HasSuffix(v.Code, globe+"\n") {
				t.Fatalf("failure = %q (%s), code = %q", v.Failure, v.Detail, v.Code)
			}
			if len(m.asked) != tc.asks {
				t.Errorf("asked %d times, want %d", len(m.asked), tc.asks)
			}
			if tc.replies[0].loop != "" {
				select {
				case <-m.gone:
				case <-time.After(3 * time.Second):
					t.Error("the model was left writing")
				}
			}
		})
	}
}

// What a build took is the provider's count, read from the socket on; where a reply of it came without one, the sum says that it is worked out.
func TestScriptBuild_CountsWhatItsModelTook(t *testing.T) {
	good := modelReply{text: inFence(globe), finish: "stop", used: &models.TokenUsage{PromptTokens: 700, CompletionTokens: 30}}
	v, _ := buildOver(t, good)
	if want := (models.BuildUse{Model: "m", PromptTokens: 700, CompletionTokens: 30}); v.Use == nil || *v.Use != want {
		t.Errorf("use = %+v, want %+v", v.Use, want)
	}
	v, _ = buildOver(t, modelReply{text: "Gladly!", finish: "stop"}, good)
	if v.Use == nil || !v.Use.Estimated || v.Use.PromptTokens <= 700 || v.Use.CompletionTokens <= 30 {
		t.Errorf("use with a reply that was not counted = %+v", v.Use)
	}
}
