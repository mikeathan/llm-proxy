package scriptsource

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"llm-proxy/internal/platform/scriptrun"
)

type fakeRunner struct {
	res   scriptrun.Result
	err   error
	calls int
}

func (f *fakeRunner) Run(_ context.Context, _ string, _ []byte) (scriptrun.Result, error) {
	f.calls++
	return f.res, f.err
}

func okDef(t *testing.T) Def {
	t.Helper()
	paths, err := PathsOf(json.RawMessage(`{"items":[{"name":"a","qty":2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return Def{ID: "total_qty", Title: "Total quantity", Code: "print(1)", Paths: paths}
}

func TestDefValidate(t *testing.T) {
	good := okDef(t)
	cases := []struct {
		name   string
		mutate func(*Def)
		ok     bool
	}{
		{"good", func(*Def) {}, true},
		{"bad id", func(d *Def) { d.ID = "Total Qty" }, false},
		{"empty id", func(d *Def) { d.ID = "" }, false},
		{"no title", func(d *Def) { d.Title = " " }, false},
		{"no code", func(d *Def) { d.Code = "" }, false},
		{"code too long", func(d *Def) { d.Code = strings.Repeat("x", MaxCodeBytes+1) }, false},
		{"no shape", func(d *Def) { d.Paths = nil }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := good
			c.mutate(&d)
			if err := d.Validate(); (err == nil) != c.ok {
				t.Fatalf("Validate = %v, want ok=%v", err, c.ok)
			}
		})
	}
}

func TestApplyReturnsCompactJSONFromTheScript(t *testing.T) {
	r := &fakeRunner{res: scriptrun.Result{Stdout: []byte("{ \"total\": 2 }\n")}}
	out, err := okDef(t).Apply(context.Background(), r, json.RawMessage(`{"items":[{"name":"b","qty":5},{"name":"c","qty":1}]}`))
	if err != nil || string(out) != `{"total":2}` {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestApplyRefusesAChangedShapeWithoutRunningTheScript(t *testing.T) {
	r := &fakeRunner{}
	_, err := okDef(t).Apply(context.Background(), r, json.RawMessage(`{"items":[{"name":"b","quantity":5}]}`))
	if !errors.Is(err, ErrShapeChanged) || r.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, r.calls)
	}
}

func TestCompatibleRules(t *testing.T) {
	stored, _ := PathsOf(json.RawMessage(`{"items":[{"name":"a","qty":2,"note":"x"},{"name":"b","qty":1}]}`))
	cases := []struct {
		name, now string
		ok        bool
	}{
		{"same", `{"items":[{"name":"b","qty":5,"note":"y"}]}`, true},
		{"an optional key missing today", `{"items":[{"name":"b","qty":5}]}`, true},
		{"an empty list", `{"items":[]}`, true},
		{"an extra key", `{"items":[{"name":"b","qty":5,"extra":1}],"more":true}`, true},
		{"a key renamed", `{"items":[{"name":"b","quantity":5}]}`, false},
		{"a type changed", `{"items":[{"name":"b","qty":"5"}]}`, false},
		{"the list is gone", `{"items":null}`, false},
		{"a different root", `[1,2]`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			now, err := PathsOf(json.RawMessage(c.now))
			if err != nil {
				t.Fatal(err)
			}
			if got := stored.Compatible(now); got != c.ok {
				t.Fatalf("Compatible = %v, want %v", got, c.ok)
			}
		})
	}
}

func TestApplyNamesWhatWentWrongWithoutShowingTheScriptsOutput(t *testing.T) {
	cases := []struct {
		name string
		res  scriptrun.Result
		err  error
		want error
	}{
		{"script failed", scriptrun.Result{Err: errors.New("exit status 1: boom"), Stdout: []byte("partial")}, nil, ErrScriptFailed},
		{"stopped by the jail", scriptrun.Result{Err: errors.New("Permission denied"), Denied: true}, nil, ErrScriptDenied},
		{"over a cap", scriptrun.Result{Err: errors.New("signal: killed"), OverCap: true}, nil, ErrScriptOverCap},
		{"output is not json", scriptrun.Result{Stdout: []byte("total is 2")}, nil, ErrBadOutput},
		{"output is empty", scriptrun.Result{Stdout: []byte("  \n")}, nil, ErrBadOutput},
		{"unconfined host", scriptrun.Result{}, scriptrun.ErrUnconfined, ErrUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := okDef(t).Apply(context.Background(), &fakeRunner{res: c.res, err: c.err}, json.RawMessage(`{"items":[{"name":"b","qty":5}]}`))
			if !errors.Is(err, c.want) || out != nil {
				t.Fatalf("out=%q err=%v, want %v", out, err, c.want)
			}
			if strings.Contains(err.Error(), "partial") || strings.Contains(err.Error(), "total is 2") {
				t.Fatalf("the script's own output is in the error: %v", err)
			}
		})
	}
}

func TestApplyRefusesInputThatIsNotJSON(t *testing.T) {
	_, err := okDef(t).Apply(context.Background(), &fakeRunner{}, json.RawMessage(`not json`))
	if !errors.Is(err, ErrBadInput) {
		t.Fatalf("err=%v", err)
	}
}
