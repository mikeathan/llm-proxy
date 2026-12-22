package stackport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/scriptbuild"
	"llm-proxy/internal/core/scriptsource"
	"llm-proxy/internal/core/widgetsource"
	"llm-proxy/internal/platform/scriptrun"
	"llm-proxy/models"
)

type scriptFake struct {
	res     scriptrun.Result
	err     error
	started chan struct{}
	release chan struct{}
}

func (f *scriptFake) Run(context.Context, string, []byte) (scriptrun.Result, error) {
	if f.started != nil {
		f.started <- struct{}{}
		<-f.release
	}
	return f.res, f.err
}

func scriptReq(t *testing.T) stacksdk.ScriptRequest {
	t.Helper()
	paths, err := scriptsource.PathsOf(json.RawMessage(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(paths)
	return stacksdk.ScriptRequest{Code: "print(1)", Paths: raw, Input: json.RawMessage(`{"a":5}`)}
}

func TestScriptRunReturnsTheScriptsJSON(t *testing.T) {
	s := NewScript(&scriptFake{res: scriptrun.Result{Stdout: []byte(`{ "total": 5 }`)}}, 2)
	res, err := s.Run(context.Background(), scriptReq(t))
	if err != nil || string(res.Output) != `{"total":5}` {
		t.Fatalf("output=%q err=%v", res.Output, err)
	}
}

func TestScriptRunTranslatesEveryNamedProblemToAFixedSentence(t *testing.T) {
	cases := []struct {
		name string
		f    *scriptFake
		req  func(stacksdk.ScriptRequest) stacksdk.ScriptRequest
		code stacksdk.Code
	}{
		{"failed", &scriptFake{res: scriptrun.Result{Err: errors.New("boom secret-looking text")}}, nil, stacksdk.CodeInvalid},
		{"denied", &scriptFake{res: scriptrun.Result{Err: errors.New("x"), Denied: true}}, nil, stacksdk.CodeDenied},
		{"over a cap", &scriptFake{res: scriptrun.Result{Err: errors.New("x"), OverCap: true}}, nil, stacksdk.CodeTimeout},
		{"not json", &scriptFake{res: scriptrun.Result{Stdout: []byte("hello")}}, nil, stacksdk.CodeInvalid},
		{"unconfined host", &scriptFake{err: scriptrun.ErrUnconfined}, nil, stacksdk.CodeUnavailable},
		{"shape changed", &scriptFake{}, func(r stacksdk.ScriptRequest) stacksdk.ScriptRequest { r.Input = json.RawMessage(`{"b":1}`); return r }, stacksdk.CodeInvalid},
		{"input not json", &scriptFake{}, func(r stacksdk.ScriptRequest) stacksdk.ScriptRequest { r.Input = json.RawMessage(`nope`); return r }, stacksdk.CodeInvalid},
		{"paths not json", &scriptFake{}, func(r stacksdk.ScriptRequest) stacksdk.ScriptRequest { r.Paths = json.RawMessage(`nope`); return r }, stacksdk.CodeInvalid},
		{"no paths", &scriptFake{}, func(r stacksdk.ScriptRequest) stacksdk.ScriptRequest { r.Paths = nil; return r }, stacksdk.CodeInvalid},
		{"empty code", &scriptFake{}, func(r stacksdk.ScriptRequest) stacksdk.ScriptRequest { r.Code = ""; return r }, stacksdk.CodeInvalid},
		{"code too long", &scriptFake{}, func(r stacksdk.ScriptRequest) stacksdk.ScriptRequest {
			r.Code = strings.Repeat("x", stacksdk.MaxScriptCodeBytes+1)
			return r
		}, stacksdk.CodeInvalid},
		{"input too large", &scriptFake{}, func(r stacksdk.ScriptRequest) stacksdk.ScriptRequest {
			r.Input = json.RawMessage(`"` + strings.Repeat("x", stacksdk.MaxScriptInputBytes) + `"`)
			return r
		}, stacksdk.CodeInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := scriptReq(t)
			if c.req != nil {
				req = c.req(req)
			}
			_, err := NewScript(c.f, 2).Run(context.Background(), req)
			if got := stacksdk.CodeOf(err); got != c.code {
				t.Fatalf("code = %q, want %q (err %v)", got, c.code, err)
			}
			if err != nil && strings.Contains(err.Error(), "secret-looking") {
				t.Fatalf("the script's own text crossed the port: %v", err)
			}
		})
	}
}

// Panels refresh on their own timers, so many may ask at once; each run may use 256 MiB. Past the limit a run is refused at once, never queued.
func TestScriptRunRefusesPastTheConcurrencyLimit(t *testing.T) {
	f := &scriptFake{res: scriptrun.Result{Stdout: []byte(`1`)}, started: make(chan struct{}, 4), release: make(chan struct{})}
	s := NewScript(f, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Run(context.Background(), scriptReq(t)); err != nil {
				t.Errorf("run: %v", err)
			}
		}()
	}
	<-f.started
	<-f.started
	_, err := s.Run(context.Background(), scriptReq(t))
	if stacksdk.CodeOf(err) != stacksdk.CodeUnavailable {
		t.Fatalf("a third run at once: want unavailable, got %v", err)
	}
	close(f.release)
	wg.Wait()
	if _, err := s.Run(context.Background(), scriptReq(t)); err != nil {
		t.Fatalf("after the others finished: %v", err)
	}
}

// The SDK's bounds and the runner's are one set of numbers; a change on one side must show here.
func TestScriptBoundsMatchTheRunner(t *testing.T) {
	if stacksdk.MaxWidgetReadings != widgetsource.MaxReadings || stacksdk.MaxWidgetCodeBytes != widgetsource.MaxCodeBytes || stacksdk.BuildWidget != string(scriptbuild.KindWidget) || stacksdk.MaxScriptInputBytes != scriptrun.MaxInputBytes || stacksdk.MaxScriptCodeBytes != scriptsource.MaxCodeBytes {
		t.Fatal("the Script port's bounds and the runner's differ")
	}
}

func builderWith(t *testing.T, ask scriptbuild.Ask) Script {
	t.Helper()
	b := scriptbuild.New(scriptbuild.Config{Ask: ask, Runner: &scriptFake{res: scriptrun.Result{Stdout: []byte(`{"n":1}`)}}})
	t.Cleanup(b.Close)
	return NewScript(&scriptFake{}, 2).WithBuilder(b)
}

func waitBuild(t *testing.T, s Script, id, want string) stacksdk.ScriptBuild {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		v, err := s.Build(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if v.State == want {
			return v
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("build never reached %q", want)
	return stacksdk.ScriptBuild{}
}

func TestScriptBuildEndToEndThroughThePort(t *testing.T) {
	s := builderWith(t, func(context.Context, string, string) (string, error) { return "```python\nprint(1)\n```", nil })
	id, err := s.StartBuild(context.Background(), stacksdk.ScriptBuildRequest{Request: "count them", Input: json.RawMessage(`{"a":1}`)})
	if err != nil || id == "" {
		t.Fatalf("id=%q err=%v", id, err)
	}
	v := waitBuild(t, s, id, "ready")
	if v.Code != "print(1)\n" || string(v.Result) != `{"n":1}` || v.Request != "count them" {
		t.Fatalf("build = %+v", v)
	}
	d, err := s.TakeBuild(context.Background(), id)
	if err != nil || d.Code != "print(1)\n" || len(d.Paths) == 0 || d.Request != "count them" {
		t.Fatalf("draft = %+v err=%v", d, err)
	}
	if _, err := s.TakeBuild(context.Background(), id); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Fatalf("a second take: %v", err)
	}
}

// The build is asked of the chat's own model, whose name the run's context carries. The build outlives that context and the lane's own replaces it, so the
// name must reach the call through both.
func TestScriptBuildIsAskedOfTheChatsModel(t *testing.T) {
	admitted, asked := make(chan string, 1), make(chan string, 1)
	b := scriptbuild.New(scriptbuild.Config{
		Admit: func(ctx context.Context) (context.Context, func(), error) {
			admitted <- models.GetModelOverride(ctx)
			return context.Background(), func() {}, nil
		},
		Ask: func(ctx context.Context, _, _ string) (string, error) {
			asked <- models.GetModelOverride(ctx)
			return "```python\nprint(1)\n```", nil
		},
		Runner: &scriptFake{res: scriptrun.Result{Stdout: []byte(`{"n":1}`)}},
	})
	t.Cleanup(b.Close)
	s := NewScript(&scriptFake{}, 2).WithBuilder(b)
	ctx, cancel := context.WithCancel(models.WithModelOverride(context.Background(), "chat-model"))
	id, err := s.StartBuild(ctx, stacksdk.ScriptBuildRequest{Request: "count them", Input: json.RawMessage(`{"a":1}`)})
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	waitBuild(t, s, id, "ready")
	if a, q := <-admitted, <-asked; a != "chat-model" || q != "chat-model" {
		t.Errorf("admitted for %q and asked of %q, want the chat's model for both", a, q)
	}
}

// A widget's build goes through the same port from the request alone, and says what it is at every step, so a stack cannot save it as a script.
func TestWidgetBuildEndToEndThroughThePort(t *testing.T) {
	var asked string
	s := builderWith(t, func(_ context.Context, _, user string) (string, error) {
		asked = user
		return "```html\n<b>readings</b>\n```", nil
	})
	id, err := s.StartBuild(context.Background(), stacksdk.ScriptBuildRequest{Kind: stacksdk.BuildWidget, Request: "make it two", Previous: "<b>1</b>", Readings: []stacksdk.WidgetReading{{Name: "CPU", Kind: "number", Unit: "%"}}})
	if err != nil {
		t.Fatal(err)
	}
	v := waitBuild(t, s, id, "ready")
	if v.Kind != stacksdk.BuildWidget || v.Code != "<b>readings</b>\n" || v.Result != nil || !strings.Contains(asked, "<b>1</b>") || !strings.Contains(asked, `"CPU": number`) {
		t.Fatalf("build = %+v, asked %q", v, asked)
	}
	if d, err := s.TakeBuild(context.Background(), id); err != nil || d.Kind != stacksdk.BuildWidget || d.Code != v.Code || d.Paths != nil {
		t.Fatalf("draft = %+v err=%v", d, err)
	}
	if _, err := s.StartBuild(context.Background(), stacksdk.ScriptBuildRequest{Kind: "page", Request: "x"}); stacksdk.CodeOf(err) != stacksdk.CodeInvalid {
		t.Errorf("an unknown kind: %v", err)
	}
}

func TestScriptBuildRefusalsAreCodedWithFixedSentences(t *testing.T) {
	release := make(chan struct{})
	s := builderWith(t, func(ctx context.Context, _, _ string) (string, error) {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return "CANNOT: x", nil
	})
	defer close(release)
	if _, err := s.StartBuild(context.Background(), stacksdk.ScriptBuildRequest{Request: " ", Input: json.RawMessage(`{}`)}); stacksdk.CodeOf(err) != stacksdk.CodeInvalid {
		t.Fatalf("empty request: %v", err)
	}
	id, err := s.StartBuild(context.Background(), stacksdk.ScriptBuildRequest{Request: "x", Input: json.RawMessage(`{"a":1}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartBuild(context.Background(), stacksdk.ScriptBuildRequest{Request: "y", Input: json.RawMessage(`{"a":1}`)}); stacksdk.CodeOf(err) != stacksdk.CodeUnavailable {
		t.Fatalf("a second build at once: %v", err)
	}
	if _, err := s.Build(context.Background(), "nope"); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Fatalf("unknown id: %v", err)
	}
	if err := s.CancelBuild(context.Background(), "nope"); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Fatalf("cancel unknown: %v", err)
	}
	if err := s.CancelBuild(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if v := waitBuild(t, s, id, "failed"); v.Failure != "cancelled" || v.Sentence == "" {
		t.Fatalf("build = %+v", v)
	}
	if _, err := s.TakeBuild(context.Background(), id); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Fatalf("taking a failed build: %v", err)
	}
}

func TestScriptBuildIsUnavailableWithoutABuilder(t *testing.T) {
	s := NewScript(&scriptFake{}, 1)
	if _, err := s.StartBuild(context.Background(), stacksdk.ScriptBuildRequest{Request: "x", Input: json.RawMessage(`{}`)}); stacksdk.CodeOf(err) != stacksdk.CodeUnavailable {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.Build(context.Background(), "x"); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Fatalf("err = %v", err)
	}
}

func TestScriptBuildBoundsMatchTheBuilder(t *testing.T) {
	if stacksdk.MaxScriptRequestRunes != scriptbuild.MaxRequestRunes {
		t.Fatal("the SDK's and the builder's request bounds differ")
	}
}

// A build's fields cross the port as they are and are held to the same bounds on both sides: past them a build is refused as invalid.
func TestScriptBuildFieldsCrossThePortWithinTheSDKBounds(t *testing.T) {
	if scriptbuild.MaxFields != stacksdk.MaxScriptFields || scriptbuild.MaxFieldPlaces != stacksdk.MaxScriptFieldPlaces {
		t.Fatal("the core's field bounds and the SDK's differ")
	}
	s := builderWith(t, func(context.Context, string, string) (string, error) { return "```python\nprint(1)\n```", nil })
	bad := stacksdk.ScriptBuildRequest{Request: "x", Input: json.RawMessage(`{"a":1}`), Fields: []stacksdk.ScriptField{{Label: "A", At: []string{"a"}}}}
	if _, err := s.StartBuild(context.Background(), bad); stacksdk.CodeOf(err) != stacksdk.CodeInvalid {
		t.Fatalf("a place that is not a pointer: %v", err)
	}
	good := stacksdk.ScriptBuildRequest{Request: "x", Input: json.RawMessage(`{"a":1}`), Fields: []stacksdk.ScriptField{{Label: "A", At: []string{"/a"}}}}
	id, err := s.StartBuild(context.Background(), good)
	if err != nil {
		t.Fatal(err)
	}
	waitBuild(t, s, id, "ready")
}
