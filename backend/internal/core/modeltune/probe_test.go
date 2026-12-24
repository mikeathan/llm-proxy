package modeltune

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeLlama answers like a llama-server that reads 100 and writes 10 tokens a second.
type fakeLlama struct {
	loadingFor int // how many health questions are answered "loading"
	broken     bool
	slow       time.Duration // before each answer
	asked      []map[string]any
	wrong      func(task int) bool
	tasks      int
	taskSays   []map[string]any
	requests   []string
}

func (f *fakeLlama) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch r.URL.Path {
	case "/health":
		if f.loadingFor > 0 {
			f.loadingFor--
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	case "/props":
		reply(map[string]any{"default_generation_settings": map[string]any{"n_ctx": 16384}})
	case "/slots":
		reply([]map[string]any{{"n_ctx": 16384, "is_processing": false}})
	case "/apply-template":
		said := body["messages"].([]any)[0].(map[string]any)["content"].(string)
		f.requests = append(f.requests, said)
		reply(map[string]any{"prompt": "<user> " + said + " <assistant>"})
	case "/tokenize":
		tokens := make([]int, len(strings.Fields(body["content"].(string))))
		for i := range tokens {
			tokens[i] = i
		}
		if strings.HasPrefix(body["content"].(string), "<user>") {
			for i := range tokens {
				tokens[i] = -1 // of the request, to tell it from the text before it
			}
		}
		reply(map[string]any{"tokens": tokens})
	case "/completion":
		if f.broken {
			http.Error(w, `{"error":{"message":"context shift is off"}}`, http.StatusInternalServerError)
			return
		}
		time.Sleep(f.slow)
		f.asked = append(f.asked, body)
		n, out := float64(len(body["prompt"].([]any))), body["n_predict"].(float64)
		reply(map[string]any{"timings": map[string]any{"prompt_n": n, "prompt_ms": n * 10, "predicted_n": out, "predicted_ms": out * 100}})
	case "/v1/chat/completions":
		n := f.tasks
		f.tasks++
		f.taskSays = append(f.taskSays, body)
		if f.wrong != nil && f.wrong(n) {
			reply(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "I cannot do that."}}}})
			return
		}
		reply(map[string]any{"choices": []any{map[string]any{"message": rightAnswers[n%len(rightAnswers)]}}})
	default:
		http.NotFound(w, r)
	}
}

func newProbe(t *testing.T, f *fakeLlama) probe {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return probe{base: srv.URL, http: srv.Client(), poll: time.Millisecond}
}

func TestProbe(t *testing.T) {
	t.Run("waits for the load and measures each length without the cache", func(t *testing.T) {
		f := &fakeLlama{loadingFor: 2}
		p := newProbe(t, f)
		if err := p.ready(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		if got := p.context(context.Background()); got != 16384 {
			t.Errorf("context = %d", got)
		}
		points, err := p.measure(context.Background(), []int{512, 2048}, 0)
		if err != nil || len(points) != 2 {
			t.Fatalf("%+v, %v", points, err)
		}
		want := 20.48 + answerTokens/10.0
		if pt := points[1]; pt.PromptTokens != 2048 || pt.ReadPerSecond != 100 || pt.WritePerSecond != 10 || pt.Seconds != want {
			t.Errorf("point %+v, want 2048 tokens at 100 and 10 a second in %v s", pt, want)
		}
		for _, q := range f.asked {
			if q["cache_prompt"] != false || q["ignore_eos"] != true || q["temperature"] != nil {
				t.Errorf("asked with %v", q)
			}
			// Each ends on a request, so what is written is an answer and not more of the text that repeats.
			prompt := q["prompt"].([]any)
			if prompt[0] != 0.0 || prompt[len(prompt)-1] != -1.0 {
				t.Errorf("the prompt goes from %v to %v", prompt[0], prompt[len(prompt)-1])
			}
		}
		if len(f.requests) != 2 || f.requests[0] == f.requests[1] {
			t.Errorf("requests %q, want one of its own for each length", f.requests)
		}
	})
	t.Run("the temperature the app sends is sent, and a context smaller than the request is not passed", func(t *testing.T) {
		f := &fakeLlama{}
		if _, err := newProbe(t, f).measure(context.Background(), []int{5}, 0.3); err != nil {
			t.Fatal(err)
		}
		if q := f.asked[0]; q["temperature"] != 0.3 || len(q["prompt"].([]any)) != 5 {
			t.Errorf("asked with %v", q)
		}
	})
	t.Run("a server that exits while loading ends the wait", func(t *testing.T) {
		gone := make(chan struct{})
		close(gone)
		if err := newProbe(t, &fakeLlama{loadingFor: 1 << 20}).ready(context.Background(), gone); !errors.Is(err, errExited) {
			t.Fatalf("ready = %v", err)
		}
	})
	t.Run("a refusal carries the server's words", func(t *testing.T) {
		if _, err := newProbe(t, &fakeLlama{broken: true}).measure(context.Background(), []int{512}, 0); err == nil || !strings.Contains(err.Error(), "context shift is off") {
			t.Fatalf("measure = %v", err)
		}
	})
}
