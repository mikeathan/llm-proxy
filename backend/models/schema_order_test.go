package models

import (
	"encoding/json"
	"testing"
)

// conv_20261223201436: propose_panel lists tool right after title, and the wire had it after actions, pieces and sort. The model never wrote it.
func TestOrderedSchema_KeepsTheAuthorsOrderAtEveryDepth(t *testing.T) {
	const authored = `{"type":"object","required":["title"],"properties":{"tool":{"type":"string"},"title":{"type":"string"},"args":{"type":"object"},` +
		`"pieces":{"type":"array","items":{"type":"object","required":["kind"],"properties":{"tool":{"type":"string"},"kind":{"type":"string"},"args":{}}}},` +
		`"either":{"anyOf":[{"type":"object","properties":{"z":{},"a":{}}},{"type":"null"}]}},"$defs":{"d":{"properties":{"y":{},"b":{}}}}}`
	schema, err := OrderedSchema(json.RawMessage(authored))
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"$defs":{"d":{"properties":{"y":{},"b":{}}}},"properties":{"title":{"type":"string"},"tool":{"type":"string"},"args":{"type":"object"},` +
		`"pieces":{"items":{"properties":{"kind":{"type":"string"},"tool":{"type":"string"},"args":{}},"required":["kind"],"type":"object"},"type":"array"},` +
		`"either":{"anyOf":[{"properties":{"z":{},"a":{}},"type":"object"},{"type":"null"}]}},"required":["title"],"type":"object"}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestOrderedSchema_LeavesWhatIsNoSchemaAsItIs(t *testing.T) {
	for in, want := range map[string]string{
		`{"properties":[1]}`: `{"properties":[1]}`,
		`{"type":"object","properties":{"properties":{"type":"object"},"items":{"type":"array"}}}`: `{"properties":{"properties":{"type":"object"},"items":{"type":"array"}},"type":"object"}`,
		`{"required":"x","properties":{"b":{"default":{"properties":1}},"a":true}}`:                `{"properties":{"b":{"default":{"properties":1}},"a":true},"required":"x"}`,
	} {
		schema, err := OrderedSchema(json.RawMessage(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got, _ := json.Marshal(schema); string(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	for _, in := range []string{`[1]`, `null`, `{`, ``} {
		if _, err := OrderedSchema(json.RawMessage(in)); err == nil {
			t.Errorf("%q is no schema", in)
		}
	}
}
