package stacksdk

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type argsInner struct {
	Label string          `json:"label"`
	Value json.RawMessage `json:"value"`
	Goals []string        `json:"goals"`
}

type argsBase struct {
	Title  string      `json:"title"`
	Pieces []argsInner `json:"pieces"`
}

type argsDraft struct {
	argsBase
	Every  int                `json:"every"`
	On     *bool              `json:"on"`
	Limits map[string]float64 `json:"limits"`
	At     time.Time          `json:"at"`
}

func TestDecodeArgs_NamesEveryWrongFieldAndWhatItMustBe(t *testing.T) {
	tests := []struct {
		name, args string
		want       []string
	}{
		{"a list for a text in an embedded struct's list", `{"title":"Today","pieces":[{"label":"ok"},{"label":["Today's Weather"]}]}`, []string{"pieces[1].label must be text, not a list"}},
		{"every wrong field at once", `{"title":["x"],"every":"soon","on":"yes"}`, []string{"title must be text, not a list", "every must be a whole number, not text", "on must be true or false, not text"}},
		{"an object for a list", `{"pieces":{"label":"x"}}`, []string{"pieces must be a list, not an object"}},
		{"a text for an object", `{"pieces":["x"]}`, []string{"pieces[0] must be an object, not text"}},
		{"a fraction for a whole number", `{"every":1.5}`, []string{"every must be a whole number, not a number with a fraction"}},
		{"a list item", `{"pieces":[{"goals":["a",3]}]}`, []string{"pieces[0].goals[1] must be text, not a number"}},
		{"a value in a map", `{"limits":{"low":"x"}}`, []string{"limits.low must be a number, not text"}},
		{"a type that reads itself", `{"at":"tomorrow"}`, []string{"at could not be read"}},
		{"a name in another case, as Go reads it", `{"Title":3}`, []string{"Title must be text, not a number"}},
		{"not an object", `["x"]`, []string{"the arguments must be an object, not a list"}},
		{"not JSON", `{"title":`, []string{"the arguments are not valid JSON"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d argsDraft
			err := DecodeArgs(json.RawMessage(tt.args), &d)
			if err == nil {
				t.Fatal("the arguments were accepted")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("%q does not say %q", err, w)
				}
			}
			if strings.Contains(err.Error(), "argsBase") || strings.Contains(err.Error(), "Go ") {
				t.Errorf("a name of the code is in the answer: %q", err)
			}
		})
	}
}

func TestDecodeArgs_ReadsGoodArgumentsAndNone(t *testing.T) {
	var d argsDraft
	if err := DecodeArgs(json.RawMessage(`{"title":"x","pieces":[{"label":"a","value":[1]}],"on":null,"other":1}`), &d); err != nil || d.Title != "x" || d.Pieces[0].Label != "a" {
		t.Fatalf("%v %+v", err, d)
	}
	for _, none := range []string{"", "null", " "} {
		if err := DecodeArgs(json.RawMessage(none), &d); err != nil {
			t.Errorf("no arguments (%q) are not a fault: %v", none, err)
		}
	}
}

func TestDecodeArgs_IsBounded(t *testing.T) {
	var d argsDraft
	err := DecodeArgs(json.RawMessage(`{"pieces":[`+strings.TrimSuffix(strings.Repeat(`{"label":[]},`, 200), ",")+`],"limits":{"`+strings.Repeat("k", 5000)+`":"x"}}`), &d)
	if err == nil || len(err.Error()) > 700 || !strings.Contains(err.Error(), "and more") {
		t.Fatalf("%v", err)
	}
}

// A model in XML text mode sends every value as text (FlexInt, backend/internal/core/tools/flexint.go).
func TestDecodeArgs_ReadsAValueSentAsText(t *testing.T) {
	var d argsDraft
	err := DecodeArgs(json.RawMessage(`{"title":"12","every":" 30 ","on":"true","limits":"{\"low\":\"1.5\"}","pieces":"[{\"label\":\"true\",\"goals\":[\"[1]\"]}]"}`), &d)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "12" || d.Every != 30 || d.On == nil || !*d.On || d.Limits["low"] != 1.5 || len(d.Pieces) != 1 || d.Pieces[0].Label != "true" || d.Pieces[0].Goals[0] != "[1]" {
		t.Errorf("%+v", d)
	}
	for _, bad := range []string{`{"every":""}`, `{"every":"1.5"}`, `{"on":"1"}`, `{"every":"null"}`} {
		if err := DecodeArgs(json.RawMessage(bad), &d); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

// A guardrail reads only the path of a call and the tool reads all of it: a number sent as text must not make the two take different paths.
func TestDecodeArgs_ARepairedCallKeepsTheOrderOfRepeatedNames(t *testing.T) {
	type check struct {
		Path string `json:"path"`
	}
	type run struct {
		Path  string `json:"path"`
		Limit int    `json:"limit"`
	}
	for _, raw := range []string{`{"path":"a","Path":"b","limit":"5"}`, `{"Path":"b","path":"a","limit":"5"}`, `{"path":"a","path":"b","limit":"5"}`} {
		var c check
		var r run
		if err := DecodeArgs(json.RawMessage(raw), &c); err != nil {
			t.Fatal(err)
		}
		if err := DecodeArgs(json.RawMessage(raw), &r); err != nil {
			t.Fatal(err)
		}
		if c.Path != r.Path || r.Limit != 5 {
			t.Errorf("%s: the check read %q and the tool %q", raw, c.Path, r.Path)
		}
	}
}
