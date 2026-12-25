package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/scriptbuild"
	"llm-proxy/internal/testing/mocks"
	"llm-proxy/models"
)

// The widget eval (ADR-0167): real models through the shipped build, from the socket to the finished widget. It needs a model server, so it is skipped unless one is
// named, and never runs with the suite:
//
//	WIDGET_EVAL_URL=http://127.0.0.1:18099 WIDGET_EVAL_OUT=/some/folder go test ./internal/app -run TestWidgetEval -v -timeout 60m
//
// The widgets it writes are then run in the real frame: WIDGET_EVAL_DIR=/some/folder npx playwright test widgets --grep eval: (in frontend/).
const (
	widgetEvalURL = "WIDGET_EVAL_URL"
	widgetEvalOut = "WIDGET_EVAL_OUT"
	// widgetEvalOnly names one case, for a check of a few minutes.
	widgetEvalOnly = "WIDGET_EVAL_ONLY"
	// widgetEvalChange is a widget to change instead, and widgetEvalAsk the request a card sends for it (stacks/agents, lookRequest).
	widgetEvalChange, widgetEvalAsk = "WIDGET_EVAL_CHANGE", "WIDGET_EVAL_ASK"
)

type widgetEvalCase struct{ id, request, previous string }

var widgetEvalCases = []widgetEvalCase{
	{id: "timer", request: "A pomodoro timer: 25 minutes of work and 5 of rest, start, pause and reset buttons, a ring that empties as time passes, and a count of finished rounds that is kept."},
	{id: "token", request: "An interactive widget where the user types text and sees it broken into tokens (with a token-bar chart of lengths), plus a matrix of deterministic pseudo-embedding " +
		"numbers for each token so the idea of text becoming vectors the transformer can work with is visible. No real model needed: the point is to illustrate tokenisation."},
	{id: "globe", request: "A slowly turning 3D wireframe globe that can be dragged round, with a slider for its speed."},
	// Three shapes that share only the third dimension, to tell help with 3D from help with one of them; the first is conv_20261225100325.
	{id: "globe3d", request: "A rotating 3D globe drawn on a canvas: a wireframe sphere globe that slowly rotates on its axis, with a small arrow/pointer indicating rotation, set against a " +
		"dark background so the globe's lines and color stand out."},
	{id: "cube3d", request: "A 3D wireframe cube that slowly turns, with a pause button."},
	{id: "orbits3d", request: "A 3D view of a sun with four planets going round it on flat rings, seen from a little above, with a pause button."},
	// conv_20261223111946: it came with a counter nobody asked for, its last box cut through and an error as it opened.
	{id: "diagram", request: "A clean flow diagram showing how an LLM processes text: (1) Tokenizer splits input text into subword tokens, (2) Embeddings convert each token to a high-dimensional " +
		"vector representing its meaning, (3) Transformer layers apply self-attention to mix information across the sequence. Arrows connect the three stages in order. Node labels: " +
		"'Tokenizer', 'Embeddings', 'Transformer'. The diagram should be educational and easy to read."},
	// conv_20261223115156: its captions were single lines of SVG text, cut off at the edge, about 6 px tall and drawn over the boxes.
	{id: "captions", request: "A diagram widget that visualizes how an LLM processes text: (1) Tokenizer — breaks input text into subword tokens; (2) Embedding layer — maps each token to a " +
		"high-dimensional vector; (3) Transformer blocks — applies self-attention and feed-forward layers to the sequence of embeddings. The diagram shows these three stages as boxes " +
		"in a flowchart with arrows, plus a short plain-language label under each box explaining what it does."},
}

// widgetEvalWanted is the cases of this run.
func widgetEvalWanted(t *testing.T) []widgetEvalCase {
	file, only := os.Getenv(widgetEvalChange), os.Getenv(widgetEvalOnly)
	if file == "" {
		return slices.DeleteFunc(slices.Clone(widgetEvalCases), func(c widgetEvalCase) bool { return only != "" && c.id != only })
	}
	code, err := os.ReadFile(file) //nolint:gosec // the path is the one who runs the eval's own
	if err != nil {
		t.Fatal(err)
	}
	return []widgetEvalCase{{id: strings.TrimSuffix(filepath.Base(file), ".html"), request: os.Getenv(widgetEvalAsk), previous: string(code)}}
}

func TestWidgetEval(t *testing.T) {
	url, out := os.Getenv(widgetEvalURL), os.Getenv(widgetEvalOut)
	if url == "" || out == "" {
		t.Skip("set " + widgetEvalURL + " and " + widgetEvalOut + " to run real models")
	}
	s := &AppServices{
		AppCtx:         &AppContext{},
		clientProvider: oneClient{proxy.NewLLMClientForLocal(url, "m", http.DefaultClient, nil)},
		Runtime:        &mocks.MockManager{ListModelsFunc: func() []models.ModelConfig { return []models.ModelConfig{{Name: "m"}} }},
	}
	builds := scriptbuild.New(scriptbuild.Config{Ask: s.scriptBuildAsk, Trace: func(msg string, f ...string) { t.Log(msg, f) }})
	defer builds.Close()
	for _, c := range widgetEvalWanted(t) {
		id, err := builds.StartWith(scriptbuild.Request{Kind: scriptbuild.KindWidget, Text: c.request, Previous: c.previous, Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		v, _ := builds.Get(id)
		for ; v.State != scriptbuild.StateReady && v.State != scriptbuild.StateFailed; v, _ = builds.Get(id) {
			time.Sleep(time.Second)
		}
		fmt.Printf("EVAL %s: %s %s after %d s, try %d, %d bytes. %s\n", c.id, v.State, v.Failure, v.ElapsedSeconds, v.Try, len(v.Code), v.Detail)
		if v.State == scriptbuild.StateReady {
			if err := os.WriteFile(filepath.Join(out, c.id+".html"), []byte(v.Code), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
