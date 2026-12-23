package stacksdk

import (
	"encoding/json"
	"strings"
	"testing"
)

const repairSchema = `{"type":"object","required":["title"],"properties":{
	"title":{"type":"string"},
	"count":{"type":"integer"},
	"ratio":{"type":"number"},
	"on":{"type":"boolean"},
	"kind":{"type":"string","enum":["number","Text"]},
	"show":{"type":"array","items":{"type":"string"}},
	"pair":{"type":"array","minItems":2,"items":{"type":"string"}},
	"days":{"type":"array","items":{"type":"integer"}},
	"args":{"type":"object"},
	"path":{"type":"string"},
	"file_paths":{"type":"array","items":{"type":"string"}},
	"command":{"type":"string"},
	"pieces":{"type":"array","items":{"type":"object","required":["tool"],"properties":{"label":{"type":"string"},"tool":{"type":"string"},"path":{"type":"string"},"size":{"$ref":"#/$defs/size"}}}},
	"limit":{"anyOf":[{"type":"integer"},{"type":"null"}]},
	"either":{"type":["string","integer"]},
	"maybe":{"type":["integer","null"]},
	"both":{"allOf":[{"type":"integer"}]},
	"free":{},
	"counts":{"type":"object","additionalProperties":{"type":"integer"}}},
	"$defs":{"size":{"type":"integer"}}}`

// Each of these has one reading, and it is the one the schema asks for.
func TestRepairArgs_ReadsACallThatCanMeanOneThing(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"a whole number as text":            {`{"count":"30"}`, `{"count":30}`},
		"a long number keeps every digit":   {`{"count":"9007199254740993"}`, `{"count":9007199254740993}`},
		"a fraction as text":                {`{"ratio":" 0.5 "}`, `{"ratio":0.5}`},
		"yes or no as text":                 {`{"on":"True"}`, `{"on":true}`},
		"a list as text":                    {`{"show":"[\"a\",\"b\"]"}`, `{"show":["a","b"]}`},
		"an object as text":                 {`{"args":"{\"read\":\"x\"}"}`, `{"args":{"read":"x"}}`},
		"the whole call as text":            {`"{\"count\":\"3\"}"`, `{"count":3}`},
		"one item where a list is wanted":   {`{"show":"cpu"}`, `{"show":["cpu"]}`},
		"one number where a list is wanted": {`{"days":"3"}`, `{"days":[3]}`},
		"one object where a list is wanted": {`{"pieces":{"tool":"w","label":["Today"]}}`, `{"pieces":[{"tool":"w","label":"Today"}]}`},
		"a list of one where text is":       {`{"title":["Today's Weather"]}`, `{"title":"Today's Weather"}`},
		"a list of one where a number is":   {`{"count":["3"]}`, `{"count":3}`},
		"deep inside":                       {`{"pieces":[{"tool":"w","label":["A"],"size":"4"}]}`, `{"pieces":[{"tool":"w","label":"A","size":4}]}`},
		"a number where text is wanted":     {`{"title":2026}`, `{"title":"2026"}`},
		"nothing for an optional value":     {`{"title":"a","count":null,"show":null}`, `{"title":"a"}`},
		"a choice in another case":          {`{"kind":"NUMBER"}`, `{"kind":"number"}`},
		"a value that may be null":          {`{"limit":"5","maybe":"6"}`, `{"limit":5,"maybe":6}`},
		"a named set of numbers":            {`{"counts":{"a":"1"}}`, `{"counts":{"a":1}}`},
	} {
		got, notes := RepairArgs(json.RawMessage(c.in), json.RawMessage(repairSchema))
		if string(got) != c.want || len(notes) == 0 {
			t.Errorf("%s: %s -> %s (%v), want %s", name, c.in, got, notes, c.want)
		}
	}
}

// Each of these is right already, has two readings or none, or names what a guardrail judges: it stays as it was written, for the tool to refuse by name.
func TestRepairArgs_LeavesEverythingElseAsItWas(t *testing.T) {
	for name, in := range map[string]string{
		"a right call":                   `{ "title" : "a", "show":["a"], "count":3, "kind":"number", "free":"3" }`,
		"a list of two for a text":       `{"title":["a","b"]}`,
		"an empty list for a text":       `{"title":[]}`,
		"a text that may be several":     `{"show":"cpu, memory"}`,
		"lines that may be several":      `{"show":"cpu\nmemory"}`,
		"a broken list as text":          `{"show":"[\"cpu\""}`,
		"an empty text for a list":       `{"show":""}`,
		"a list that needs two":          `{"pair":"a"}`,
		"an object in an envelope":       `{"pieces":{"piece":[{"tool":"w"}]}}`,
		"words for a number":             `{"count":"three"}`,
		"a fraction for a whole number":  `{"count":"3.5"}`,
		"a number with a unit":           `{"count":"30s"}`,
		"yes for true":                   `{"on":"yes"}`,
		"one for true":                   `{"on":1}`,
		"an object for a text":           `{"title":{"text":"a"}}`,
		"a value of two types":           `{"either":["a"]}`,
		"a null that is allowed":         `{"limit":null,"maybe":null}`,
		"a null that is required":        `{"title":null}`,
		"an unknown choice":              `{"kind":"graph"}`,
		"a schema that is joined":        `{"both":"3"}`,
		"a value nobody declared":        `{"other":"3"}`,
		"a list for a path":              `{"path":["/etc/passwd"]}`,
		"a path for a list":              `{"file_paths":"/etc/passwd"}`,
		"a list for a command":           `{"command":["rm"]}`,
		"a list for a tool, deep inside": `{"pieces":[{"tool":["w"]}]}`,
		"a repeated name":                `{"count":"1","count":"2"}`,
		"a repeated name, another case":  `{"count":"1","Count":"2"}`,
		"not JSON":                       `{"count":`,
		"nothing":                        ``,
		"a list for a call":              `[1]`,
	} {
		if got, notes := RepairArgs(json.RawMessage(in), json.RawMessage(repairSchema)); string(got) != in || len(notes) != 0 {
			t.Errorf("%s: %s -> %s (%v), want it unchanged", name, in, got, notes)
		}
	}
}

func TestRepairArgs_ASchemaThatSaysNothingChangesNothing(t *testing.T) {
	loop := `{"type":"object","properties":{"a":{"$ref":"#/$defs/a"}},"$defs":{"a":{"$ref":"#/$defs/a"}}}`
	for _, schema := range []string{``, `null`, `{}`, `{"type":"object"}`, `not json`, `{"properties":[]}`, `{"type":"object","properties":{"a":{"$ref":"https://x/y"}}}`, loop} {
		if got, notes := RepairArgs(json.RawMessage(`{"a":["1"]}`), json.RawMessage(schema)); string(got) != `{"a":["1"]}` || notes != nil {
			t.Errorf("%s: %s %v", schema, got, notes)
		}
	}
}

// A note goes to the log: it names fields and kinds, never what the owner or the model wrote.
func TestRepairArgs_NotesNameFieldsNeverValues(t *testing.T) {
	_, notes := RepairArgs(json.RawMessage(`{"title":["my secret"],"counts":{"also-secret":"77123"}}`), json.RawMessage(repairSchema))
	text := strings.Join(notes, "; ")
	if !strings.Contains(text, "title") || !strings.Contains(text, "counts") || strings.Contains(text, "secret") || strings.Contains(text, "77123") {
		t.Errorf("notes = %q", text)
	}
	many := `{"pieces":[` + strings.TrimSuffix(strings.Repeat(`{"tool":"w","label":["a"]},`, 40), ",") + `]}`
	if _, notes := RepairArgs(json.RawMessage(many), json.RawMessage(repairSchema)); len(notes) > maxArgProblems {
		t.Errorf("%d notes", len(notes))
	}
}

// Repairing twice is repairing once, and what it returns is always JSON when it was given JSON.
func FuzzRepairArgs(f *testing.F) {
	for _, s := range []string{`{"show":"a"}`, `{"title":[["x"]]}`, `{"pieces":"[{\"tool\":\"w\",\"label\":[1]}]"}`, `"\"{}\""`, `{"count":"1e5"}`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		once, _ := RepairArgs(json.RawMessage(in), json.RawMessage(repairSchema))
		if json.Valid([]byte(in)) && !json.Valid(once) {
			t.Fatalf("%q became %q", in, once)
		}
		if twice, _ := RepairArgs(once, json.RawMessage(repairSchema)); string(twice) != string(once) {
			t.Fatalf("%q -> %q -> %q", in, once, twice)
		}
	})
}
