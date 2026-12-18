package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// leaves collects every string and every number text in a document.
func leaves(v any, out *[]string) {
	switch x := v.(type) {
	case string:
		*out = append(*out, x)
	case json.Number:
		*out = append(*out, x.String())
	case map[string]any:
		for _, e := range x {
			leaves(e, out)
		}
	case []any:
		for _, e := range x {
			leaves(e, out)
		}
	}
}

// minLeafLength skips values too short to tell from the prompt's own words ("3", "0", "id"). A longer value counts as present only as a
// whole token: "ring" is not in the word "string".
const minLeafLength = 4

// TestBuildPromptHoldsNoValue is the owner's R2 rule as a test: the builder sees the shape of a source, never its values.
func TestBuildPromptHoldsNoValue(t *testing.T) {
	cases, err := LoadCases(casesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			system, user, err := BuildPrompt(c)
			if err != nil {
				t.Fatal(err)
			}
			prompt := system + "\n" + user
			checked := 0
			for _, in := range c.Inputs {
				var doc any
				dec := json.NewDecoder(strings.NewReader(string(in.Data)))
				dec.UseNumber()
				if err := dec.Decode(&doc); err != nil {
					t.Fatal(err)
				}
				var vals []string
				leaves(doc, &vals)
				for _, v := range vals {
					if len(v) < minLeafLength {
						continue
					}
					checked++
					if regexp.MustCompile(`(^|[^A-Za-z0-9.])` + regexp.QuoteMeta(v) + `($|[^A-Za-z0-9])`).MatchString(prompt) {
						t.Errorf("the prompt holds the value %q", v)
					}
				}
			}
			t.Logf("%d values checked", checked)
		})
	}
}

func TestBuildPromptShowsRequestAndShape(t *testing.T) {
	c := Case{ID: "x", Kind: KindOrdinary, Request: "Add them up.", Inputs: []Input{
		{Data: json.RawMessage(`{"n":[1,2]}`)}, {Data: json.RawMessage(`{"n":[3]}`)},
	}}
	_, user, err := BuildPrompt(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Add them up.", `{"n": [number]}`} {
		if !strings.Contains(user, want) {
			t.Errorf("user message lacks %q: %s", want, user)
		}
	}
	if !strings.Contains(systemPrompt, fmt.Sprintf("%q", cannotPrefix+" ")[1:len(cannotPrefix)+2]) {
		t.Error("the system prompt must name the CANNOT reply")
	}
	if _, _, err := BuildPrompt(Case{ID: "bad", Inputs: []Input{{Data: json.RawMessage(`{`)}}}); err == nil {
		t.Fatal("a broken input must be refused")
	}
}
