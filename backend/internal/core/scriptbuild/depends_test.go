package scriptbuild

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/internal/platform/scriptrun"
)

// callsInput is what a script over two MCP calls is given: each call's whole answer under its name, as nodeherder answered in conv_20261221202410.
const callsInput = `{"rain-sensor":{"status":"success","data":[{"expose":"water_leak","values":[{"value":false}]}]},` +
	`"garden":{"status":"success","data":[{"expose":"temperature","values":[{"value":21.46}]}]}}`

var callsFields = []Field{
	{Label: "water_leak", At: []string{"/rain-sensor/data/0/values/0/value"}},
	{Label: "temperature", At: []string{"/garden/data/0/values/0/value"}},
}

// roomsInput is one call whose answer is a list of named readings, for scripts that rank and filter.
const roomsInput = `{"rooms":{"status":"success","data":[{"name":"attic","values":[{"value":3}]},{"name":"cellar","values":[{"value":5}]},{"name":"hall","values":[{"value":4}]}]}}`

var roomsFields = []Field{{Label: "temperature", At: []string{"/rooms/data/0/values/0/value", "/rooms/data/1/values/0/value", "/rooms/data/2/values/0/value"}}}

// goScripts runs, for each script the builder wrote, a Go stand-in on the input it is really given, so every run the check makes (the dry run, the
// baseline and each changed input) is computed from that input as the script would compute it.
type goScripts struct {
	mu   sync.Mutex
	by   map[string]func(doc map[string]any) any
	runs int
}

func (g *goScripts) Run(_ context.Context, code string, input []byte) (scriptrun.Result, error) {
	g.mu.Lock()
	g.runs++
	f := g.by[strings.TrimSpace(code)]
	g.mu.Unlock()
	var doc map[string]any
	if err := json.Unmarshal(input, &doc); err != nil || f == nil {
		return scriptrun.Result{Err: fmt.Errorf("no stand-in for %q", code)}, nil
	}
	out, err := json.Marshal(f(doc))
	if err != nil {
		return scriptrun.Result{Err: err}, nil
	}
	return scriptrun.Result{Stdout: out}, nil
}

func dig(v any, keys ...any) any {
	for _, k := range keys {
		switch key := k.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[key]
		case int:
			l, _ := v.([]any)
			if key >= len(l) {
				return nil
			}
			v = l[key]
		}
	}
	return v
}

func leak(doc map[string]any) any { return dig(doc, "rain-sensor", "data", 0, "values", 0, "value") }
func temp(doc map[string]any) any { return dig(doc, "garden", "data", 0, "values", 0, "value") }
func tempF(doc map[string]any) float64 {
	t, _ := temp(doc).(float64)
	return t
}

type reading struct {
	name  string
	value float64
}

func rooms(doc map[string]any) []reading {
	list, _ := dig(doc, "rooms", "data").([]any)
	var out []reading
	for i := range list {
		name, _ := dig(list, i, "name").(string)
		v, _ := dig(list, i, "values", 0, "value").(float64)
		out = append(out, reading{name, v})
	}
	return out
}

// scriptsAsked answers each ask with the next script, as a fenced block, and records what each ask was told.
func scriptsAsked(codes ...string) (Ask, *[]string) {
	var mu sync.Mutex
	var asked []string
	return func(_ context.Context, _, user string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, user)
		return "```python\n" + codes[min(len(asked), len(codes))-1] + "\n```", nil
	}, &asked
}

func buildWith(t *testing.T, g *goScripts, ask Ask, input string, fields []Field) View {
	t.Helper()
	s := New(Config{Ask: ask, Runner: g})
	t.Cleanup(s.Close)
	id, err := s.StartWith(Request{Text: "show the leak sensor and the garden temperature", Input: json.RawMessage(input), Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	return waitFor(t, s, id, StateReady)
}

// The live case: the declared value was at data[0].values[0].value, the script printed the envelope's status beside it ("success" for false), and the
// dry run passed. The answer does not move when water_leak does, and it repeats another value of that answer, so the build's one re-ask is used, told
// which value it skipped and none of the data.
func TestADryRunThatSkipsADeclaredValueForAnotherOfItsAnswerIsAskedOnce(t *testing.T) {
	g := &goScripts{by: map[string]func(map[string]any) any{
		"status": func(doc map[string]any) any {
			return map[string]any{"rain_status": dig(doc, "rain-sensor", "status"), "temperature": temp(doc)}
		},
		"value": func(doc map[string]any) any { return map[string]any{"water_leak": leak(doc), "temperature": temp(doc)} },
	}}
	ask, asked := scriptsAsked("status", "value")
	v := buildWith(t, g, ask, callsInput, callsFields)
	if v.Try != 2 || v.Code != "value\n" || string(v.Result) != `{"temperature":21.46,"water_leak":false}` {
		t.Fatalf("the second script is the build: %+v", v)
	}
	second := (*asked)[1]
	if !strings.Contains(second, "water_leak") || strings.Contains(second, "temperature, ") {
		t.Errorf("the re-ask names the skipped value only:\n%s", second)
	}
	problem := second[strings.Index(second, "What went wrong:"):]
	for _, value := range []string{"success", "21.46", "false"} {
		// The fixed rule text says "true/false", so a boolean is looked for in what the core wrote about this script.
		if strings.Contains(problem, value) || value != "false" && strings.Contains(second, value) {
			t.Errorf("a value of the data, %q, reached the re-ask:\n%s", value, second)
		}
	}
}

// A second script that still skips the value is kept: the check never fails a build, it only spends the one re-ask.
func TestTheSecondScriptIsKeptEvenWhenItStillSkipsTheValue(t *testing.T) {
	g := &goScripts{by: map[string]func(map[string]any) any{
		"status": func(doc map[string]any) any { return map[string]any{"rain": dig(doc, "rain-sensor", "status")} },
	}}
	ask, asked := scriptsAsked("status")
	v := buildWith(t, g, ask, callsInput, callsFields)
	if v.Try != 2 || len(*asked) != 2 {
		t.Fatalf("one re-ask, then the result is kept: %+v, asks %d", v, len(*asked))
	}
}

// Scripts that transform the declared values are never asked again, even when they also print another value of the same answer: the answer moves
// when the value does.
func TestScriptsThatTransformTheValuesAreNotAskedAgain(t *testing.T) {
	cases := map[string]struct {
		input  string
		fields []Field
		script func(map[string]any) any
	}{
		"boolean to words": {callsInput, callsFields, func(doc map[string]any) any {
			word := "dry"
			if leak(doc) == true {
				word = "leak!"
			}
			return map[string]any{"status": dig(doc, "rain-sensor", "status"), "leak": word, "temperature": temp(doc)}
		}},
		"rounding": {callsInput, callsFields, func(doc map[string]any) any {
			return map[string]any{"status": dig(doc, "garden", "status"), "leak": leak(doc), "temperature": math.Round(tempF(doc))}
		}},
		"unit conversion": {callsInput, callsFields, func(doc map[string]any) any {
			return map[string]any{"status": dig(doc, "garden", "status"), "leak": leak(doc), "fahrenheit": tempF(doc)*9/5 + 32}
		}},
		"ranking": {roomsInput, roomsFields, func(doc map[string]any) any {
			r := rooms(doc)
			sort.Slice(r, func(i, j int) bool { return r[i].value > r[j].value })
			return []string{r[0].name}
		}},
		"filtering": {roomsInput, roomsFields, func(doc map[string]any) any {
			var cold []string
			for _, r := range rooms(doc) {
				if r.value < 4 {
					cold = append(cold, r.name)
				}
			}
			return cold
		}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			g := &goScripts{by: map[string]func(map[string]any) any{"s": c.script}}
			ask, asked := scriptsAsked("s")
			if v := buildWith(t, g, ask, c.input, c.fields); v.Try != 1 || len(*asked) != 1 {
				t.Fatalf("a transform was asked again: %+v", v)
			}
			if g.runs < 3 {
				t.Fatalf("each case repeats another value of its answer, so the check must have rerun it (dry run, baseline, a change): %d runs", g.runs)
			}
		})
	}
}

// A script that repeats nothing else of the answer is not checked at all: no rerun is spent, whatever it printed.
func TestNoRerunIsSpentWhenTheAnswerRepeatsNothingElse(t *testing.T) {
	g := &goScripts{by: map[string]func(map[string]any) any{"s": func(map[string]any) any { return map[string]any{"leak": "unknown"} }}}
	ask, _ := scriptsAsked("s")
	if v := buildWith(t, g, ask, callsInput, callsFields); v.Try != 1 || g.runs != 1 {
		t.Fatalf("view %+v after %d runs", v, g.runs)
	}
}

// The reruns are bounded: a build with many fields stops checking at maxCheckRuns and counts what it could not check as read.
func TestTheRerunsAreBounded(t *testing.T) {
	var parts []string
	var fields []Field
	for i := range MaxFields {
		parts = append(parts, fmt.Sprintf(`"c%d":{"status":"success","v":"text %d"}`, i, i))
		fields = append(fields, Field{Label: fmt.Sprintf("v%d", i), At: []string{fmt.Sprintf("/c%d/v", i)}})
	}
	g := &goScripts{by: map[string]func(map[string]any) any{"s": func(doc map[string]any) any { return dig(doc, "c0", "status") }}}
	ask, _ := scriptsAsked("s")
	buildWith(t, g, ask, "{"+strings.Join(parts, ",")+"}", fields)
	// The first dry run, the check's runs (its baseline included), and the second script's dry run, which is never checked.
	if g.runs > 1+maxCheckRuns+1 {
		t.Fatalf("%d runs, over the bound", g.runs)
	}
}

// Fields are checked at the start: too many, too many places, or a place that is not a pointer is refused before any model run.
func TestFieldsOutOfBoundsAreRefused(t *testing.T) {
	s := New(Config{Ask: answer("x"), Runner: runnerFake{}})
	defer s.Close()
	many := make([]Field, MaxFields+1)
	for i := range many {
		many[i] = Field{Label: "x", At: []string{"/a"}}
	}
	wide := Field{Label: "x", At: make([]string, MaxFieldPlaces+1)}
	for i := range wide.At {
		wide.At[i] = "/a"
	}
	for name, fields := range map[string][]Field{"many": many, "wide": {wide}, "not a pointer": {{Label: "x", At: []string{"a"}}}, "no place": {{Label: "x"}}} {
		if _, err := s.StartWith(Request{Text: "x", Input: json.RawMessage(`{"a":1}`), Fields: fields}); err != ErrInvalid {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// A check run honours the build's context: once it has ended, nothing more is run and the field counts as read.
func TestACheckRunStopsWhenTheBuildsContextEnds(t *testing.T) {
	g := &goScripts{by: map[string]func(map[string]any) any{"s": func(map[string]any) any { return 1 }}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := check{s: New(Config{Runner: g}), ctx: ctx, input: json.RawMessage(callsInput)}
	if _, ok := c.run(map[string]any{}); ok || g.runs != 0 {
		t.Fatalf("ran %d times after the context ended", g.runs)
	}
	if !c.depends(callsFields[0]) {
		t.Fatal("a field that could not be checked counts as read")
	}
}

// The check never fails a build: when the re-ask's script crashes, the first script, which ran and printed an answer a panel can draw, is the build.
func TestAFirstScriptSetAsideByTheCheckIsKeptWhenTheSecondFails(t *testing.T) {
	g := &goScripts{by: map[string]func(map[string]any) any{
		"status": func(doc map[string]any) any { return map[string]any{"rain": dig(doc, "rain-sensor", "status")} },
	}}
	ask, asked := scriptsAsked("status", "no stand-in, so it crashes")
	v := buildWith(t, g, ask, callsInput, callsFields)
	if len(*asked) != 2 || v.Code != "status\n" || string(v.Result) != `{"rain":"success"}` {
		t.Fatalf("the first script is kept: %+v, asks %d", v, len(*asked))
	}
}

// A working first script is not lost because the re-ask was stopped for the lane or the time: only the owner's own stop discards it.
func TestAFirstScriptSetAsideByTheCheckSurvivesAStoppedReAsk(t *testing.T) {
	for name, stop := range map[string]string{"the lane takes the model back": "lane", "out of time": "time", "the owner cancels": "owner"} {
		t.Run(name, func(t *testing.T) {
			g := &goScripts{by: map[string]func(map[string]any) any{
				"status": func(doc map[string]any) any { return map[string]any{"rain": dig(doc, "rain-sensor", "status")} },
			}}
			laneCtx, takeBack := context.WithCancel(context.Background())
			defer takeBack()
			reAsked := make(chan struct{})
			asks := 0
			ask := func(ctx context.Context, _, _ string) (string, error) {
				if asks++; asks == 1 {
					return "```python\nstatus\n```", nil
				}
				close(reAsked)
				<-ctx.Done()
				return "", ctx.Err()
			}
			cfg := Config{Ask: ask, Runner: g, Admit: func(context.Context) (context.Context, func(), error) { return laneCtx, func() {}, nil }}
			if stop == "time" {
				cfg.Timeout = 200 * time.Millisecond
			}
			s := New(cfg)
			defer s.Close()
			id, err := s.StartWith(Request{Text: "show the leak sensor", Input: json.RawMessage(callsInput), Fields: callsFields})
			if err != nil {
				t.Fatal(err)
			}
			<-reAsked
			switch stop {
			case "lane":
				takeBack()
			case "owner":
				s.Cancel(id)
				if v := waitFor(t, s, id, StateFailed); v.Failure != FailureCancelled {
					t.Fatalf("the owner's stop ends the build: %+v", v)
				}
				return
			}
			if v := waitFor(t, s, id, StateReady); v.Code != "status\n" || string(v.Result) != `{"rain":"success"}` {
				t.Fatalf("the first script is the build: %+v", v)
			}
		})
	}
}
