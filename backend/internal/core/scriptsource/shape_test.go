package scriptsource

import (
	"encoding/json"
	"testing"
)

func docs(s ...string) []json.RawMessage {
	out := make([]json.RawMessage, len(s))
	for i, d := range s {
		out[i] = json.RawMessage(d)
	}
	return out
}

func TestShapeOf(t *testing.T) {
	cases := []struct {
		name string
		in   []json.RawMessage
		want string
	}{
		{"leaves", docs(`{"a":1,"b":"x","c":true,"d":null}`), `{"a": number, "b": string, "c": boolean, "d": null}`},
		{"list of objects", docs(`{"o":[{"id":"a","t":1.5},{"id":"b","t":2}]}`), `{"o": [{"id": string, "t": number}]}`},
		{"optional key", docs(`{"i":[{"n":"a","p":1},{"n":"b"}]}`), `{"i": [{"n": string, "p?": number}]}`},
		{"optional across documents", docs(`{"i":[{"n":"a","p":1}]}`, `{"i":[{"n":"b"}]}`), `{"i": [{"n": string, "p?": number}]}`},
		{"empty list in one document", docs(`{"e":[{"n":"a"}]}`, `{"e":[]}`), `{"e": [{"n": string}]}`},
		{"empty list everywhere", docs(`{"e":[]}`), `{"e": []}`},
		{"mixed types", docs(`{"v":1}`, `{"v":"1"}`), `{"v": number|string}`},
		{"top level list", docs(`[1,2]`), `[number]`},
		{"nested list inside a list keeps the size field", docs(`{"Items":[{"Name":"a","MediaSources":[{"Size":123}]},{"Name":"b"}],"TotalRecordCount":2}`),
			`{"Items": [{"MediaSources?": [{"Size": number}], "Name": string}], "TotalRecordCount": number}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ShapeOf(c.in...)
			if err != nil || got != c.want {
				t.Fatalf("got %q (%v), want %q", got, err, c.want)
			}
		})
	}
	if _, err := ShapeOf(json.RawMessage(`{`)); err == nil {
		t.Fatal("a broken document must be refused")
	}
}
