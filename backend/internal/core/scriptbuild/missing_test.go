package scriptbuild

import (
	"encoding/json"
	"strings"
	"testing"
)

// The live case (2026-12-23): the temperature was in the data, the script looked for it in the wrong place and printed what it is told to print for a value
// it cannot find, and the dry run passed.
func TestAValueTheScriptDidNotFindIsAskedForOnce(t *testing.T) {
	g := &goScripts{by: map[string]func(map[string]any) any{
		`o = {"garden_temperature": 1}`: func(doc map[string]any) any {
			return map[string]any{"garden_temperature": "not found", "leak": leak(doc), "secret-room": "not found"}
		},
		"right": func(doc map[string]any) any {
			return map[string]any{"garden_temperature": temp(doc), "leak": leak(doc)}
		},
	}}
	ask, asked := scriptsAsked(`o = {"garden_temperature": 1}`, "right")
	v := buildWith(t, g, ask, callsInput, nil)
	if v.Try != 2 || v.Code != "right\n" {
		t.Fatalf("%+v", v)
	}
	second := (*asked)[1]
	if !strings.Contains(second, "did not find every value") {
		t.Errorf("it is told that the script ran and what it lacks:\n%s", second)
	}
	if !strings.Contains(second, `"not found" for garden_temperature`) || strings.Contains(second, "secret-room") {
		t.Errorf("only a name the script itself wrote is repeated, never one of the data:\n%s", second)
	}
}

func TestAValueThatIsStillNotFoundIsTheAnswer(t *testing.T) {
	missing := func(map[string]any) any { return map[string]any{"a": "not found", "b": 1} }
	g := &goScripts{by: map[string]func(map[string]any) any{"one": missing, "two": missing}}
	ask, asked := scriptsAsked("one", "two")
	if v := buildWith(t, g, ask, callsInput, nil); v.Code != "two\n" || len(*asked) != 2 || !strings.Contains(string(v.Result), "not found") {
		t.Errorf("a value may really be missing: %+v", v)
	}
}

func TestMissingValues(t *testing.T) {
	for name, c := range map[string]struct {
		in, out string
		want    int
	}{
		"one of a record":            {`{}`, `{"a":"not found","b":1}`, 1},
		"as written in another case": {`{}`, `{"a":"Not found"}`, 1},
		"the whole answer":           {`{}`, `"not found"`, 1},
		"inside a record":            {`{}`, `{"a":{"x":"not found","y":2}}`, 1},
		"a key of every row":         {`{}`, `[{"n":"a","v":"not found"},{"n":"b","v":"not found"}]`, 1},
		"a key of some rows":         {`{}`, `[{"n":"a","v":"not found"},{"n":"b","v":3}]`, 0},
		"rows of plain values":       {`{}`, `["not found","x"]`, 0},
		"part of a text":             {`{}`, `{"a":"page not found today"}`, 0},
		"a value of the data":        {`{"s":"not found"}`, `{"a":"not found"}`, 0},
		"nothing missing":            {`{}`, `{"a":1}`, 0},
	} {
		if got, _ := missingValues(json.RawMessage(c.in), json.RawMessage(c.out), ""); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}
