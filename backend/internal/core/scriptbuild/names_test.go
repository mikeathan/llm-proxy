package scriptbuild

import (
	"encoding/json"
	"strings"
	"testing"
)

// The live case (conv_20261221214235): a script asked for a temperature, a leak sensor and an alert printed [5.5, false, "none"], which a panel can draw
// but nobody can read. It is written again once, told to name each value and none of the data.
func TestABareListOfDifferentThingsIsAskedOnceForNames(t *testing.T) {
	g := &goScripts{by: map[string]func(map[string]any) any{
		"bare": func(doc map[string]any) any { return []any{temp(doc), leak(doc)} },
		"named": func(doc map[string]any) any {
			return map[string]any{"garden_temperature": temp(doc), "water_leak": leak(doc)}
		},
	}}
	ask, asked := scriptsAsked("bare", "named")
	v := buildWith(t, g, ask, callsInput, callsFields)
	if v.Try != 2 || v.Code != "named\n" {
		t.Fatalf("the script that names its values is the build: %+v", v)
	}
	second := (*asked)[1]
	if !strings.Contains(second, "without saying what each one is") || strings.Contains(second, "crashed") || strings.Contains(second, "21.46") {
		t.Errorf("the re-ask says what is wrong, and no value of the data:\n%s", second)
	}
}

// Names are a matter of how the answer reads, so a script that never gives them is still a build.
func TestABareListIsKeptWhenTheSecondScriptPrintsOneToo(t *testing.T) {
	g := &goScripts{by: map[string]func(map[string]any) any{"bare": func(doc map[string]any) any { return []any{temp(doc), leak(doc)} }}}
	ask, asked := scriptsAsked("bare")
	if v := buildWith(t, g, ask, callsInput, callsFields); v.Try != 2 || len(*asked) != 2 || string(v.Result) != `[21.46,false]` {
		t.Fatalf("%+v after %d asks", v, len(*asked))
	}
}

func TestUnnamedValues(t *testing.T) {
	two := `{"a":{"v":21.5},"b":{"v":4}}`
	twoFields := []Field{{Label: "A", At: []string{"/a/v"}}, {Label: "B", At: []string{"/b/v"}}}
	list := `{"a":{"v":["x","y"]}}`
	listField := []Field{{Label: "names", At: []string{"/a/v/0", "/a/v/1"}}}
	cases := map[string]struct {
		input, out string
		fields     []Field
		want       bool
	}{
		"values of different kinds":             {two, `[21.5,"none"]`, nil, true},
		"values of one kind from two fields":    {two, `[21.5,4]`, twoFields, true},
		"a list of one field's values":          {list, `["y","x"]`, listField, false},
		"numbers nothing declared":              {two, `[21.5,4]`, nil, false},
		"a value not found among its own kind":  {two, `["x","not found"]`, nil, false},
		"one value":                             {two, `[21.5]`, twoFields, false},
		"a record":                              {two, `{"a":21.5,"b":4}`, twoFields, false},
		"records":                               {two, `[{"a":21.5},{"b":4}]`, twoFields, false},
		"two fields that hold the same reading": {`{"a":{"v":4},"b":{"v":4}}`, `[4,9]`, twoFields, false},
	}
	for name, c := range cases {
		if got := unnamedValues(json.RawMessage(c.input), json.RawMessage(c.out), c.fields); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
