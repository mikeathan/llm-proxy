package pick

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func decode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// nodeherder is the shape Nodeherder's query_device answered on 2026-12-02 (values shortened).
const nodeherder = `{"status":"success","data":[{"expose":"temperature","values":[{"value":9.1,"unit":"°C","formatted_time":"2026-12-02T12:50:47Z"},{"value":9.3,"unit":"°C","formatted_time":"2026-12-02T12:55:47Z"}]},{"expose":"humidity","values":[{"value":86,"unit":"%"}]}]}`

func TestGet(t *testing.T) {
	doc := decode(t, nodeherder)
	cases := []struct {
		path  string
		want  any
		found bool
	}{
		{"", doc, true},
		{"status", "success", true},
		{"data[0].expose", "temperature", true},
		{"data[0].values[1].value", 9.3, true},
		{"data[1].values[0].unit", "%", true},
		{"data[*].expose", []any{"temperature", "humidity"}, true},
		{"data[0].values[*].value", []any{9.1, 9.3}, true},
		{"data[*].values[*].value", []any{[]any{9.1, 9.3}, []any{86.0}}, true},
		{"data[5].expose", nil, false},
		{"missing", nil, false},
		{"status.deeper", nil, false},
		{"data.expose", nil, false},
		{"[0]", nil, false},
	}
	for _, c := range cases {
		p, err := Parse(c.path)
		if err != nil {
			t.Fatalf("%q: %v", c.path, err)
		}
		got, found := p.Get(doc)
		if found != c.found || (found && !reflect.DeepEqual(got, c.want)) {
			t.Errorf("%q: got %#v %v, want %#v %v", c.path, got, found, c.want, c.found)
		}
	}
}

func TestGet_KeysWithSpacesAndSymbols(t *testing.T) {
	doc := decode(t, `{"Blocked today":{"µg/m³":12},"a-b":[true]}`)
	for path, want := range map[string]any{"Blocked today.µg/m³": 12.0, "a-b[0]": true} {
		p, err := Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := p.Get(doc); !ok || got != want {
			t.Errorf("%q: %#v %v", path, got, ok)
		}
	}
}

func TestParse_Refuses(t *testing.T) {
	for _, bad := range []string{".a", "a..b", "a.", "a[", "a[x]", "a[-1]", "a[01]", "a[ 1]", "a]", "a.[0]", "a[100000]", strings.Repeat("a.", 20) + "a", strings.Repeat("x", MaxLen+1)} {
		if _, err := Parse(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q should be refused, got %v", bad, err)
		}
	}
}

func TestPath_Facts(t *testing.T) {
	p, _ := Parse("data[*].value")
	if !p.HasAll() || p.Root() || p.String() != "data[*].value" {
		t.Errorf("facts: %v %v %q", p.HasAll(), p.Root(), p.String())
	}
	root, _ := Parse("")
	if !root.Root() || root.HasAll() {
		t.Error("the empty path is the whole answer")
	}
}

// blueairStates is the shape of a Blueair /r/initial device's states (SenML records), from dahlb/blueair_api's intermediate representation.
const blueairStates = `{"states":[{"n":"standby","vb":false,"t":1765900000},{"n":"fanspeed","v":37,"t":1765900000},{"n":"filterusage","v":12,"t":1765900000}],"ids":[{"id":7,"on":true}]}`

func TestGet_ItemByName(t *testing.T) {
	doc := decode(t, blueairStates)
	cases := []struct {
		path  string
		want  any
		found bool
	}{
		{"states[n=fanspeed].v", 37.0, true},
		{"states[n=standby].vb", false, true},
		{"states[n=filterusage]", map[string]any{"n": "filterusage", "v": 12.0, "t": 1765900000.0}, true},
		{"ids[id=7].on", true, true},   // a number matches by its JSON text
		{"ids[on=true].id", 7.0, true}, // so does a yes/no
		{"states[n=nothing].v", nil, false},
		{"states[x=fanspeed].v", nil, false},
		{"ids[id=7.0].on", nil, false}, // the text must be the number as JSON writes it
		{"status[n=a]", nil, false},
	}
	for _, c := range cases {
		p, err := Parse(c.path)
		if err != nil {
			t.Fatalf("%q: %v", c.path, err)
		}
		got, found := p.Get(doc)
		if found != c.found || (found && !reflect.DeepEqual(got, c.want)) {
			t.Errorf("%q: got %#v %v, want %#v %v", c.path, got, found, c.want, c.found)
		}
	}
}

func TestParse_RefusesBadItemByName(t *testing.T) {
	for _, bad := range []string{"a[=x]", "a[n=]", "a[n=x=y]", "a[n.m=x]", "a[ n=x]", "a[n=x ]", "a[n=[x]"} {
		if _, err := Parse(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q should be refused, got %v", bad, err)
		}
	}
}

// A builder writes Python, so a path is also told as the subscripts that read it from the top of a document: a key never reads as a variable of the
// script (a path that starts with data once read as the script's own data variable), and the two steps Python has no subscript for say what they do.
func TestSubscripts(t *testing.T) {
	cases := map[string]string{
		"":                                     "",
		"status":                               `["status"]`,
		"data[0].values[0].value":              `["data"][0]["values"][0]["value"]`,
		"items[*].v":                           `["items"][every item]["v"]`,
		"data[expose=battery].values[0].value": `["data"][the item whose "expose" is "battery"]["values"][0]["value"]`,
		"sensors[id=3].on":                     `["sensors"][the item whose "id" is 3 or "3"]["on"]`,
		`a"b.c`:                                `["a\"b"]["c"]`,
	}
	for raw, want := range cases {
		p, err := Parse(raw)
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if got := p.Subscripts(); got != want {
			t.Errorf("%q: got %s, want %s", raw, got, want)
		}
	}
}

// Places names every value a path reads as an RFC 6901 pointer, so a check that changes those values needs no copy of this grammar.
func TestPlaces(t *testing.T) {
	doc := decode(t, nodeherder)
	cases := map[string][]string{
		"status":                       {"/status"},
		"data[0].values[1].value":      {"/data/0/values/1/value"},
		"data[expose=humidity].expose": {"/data/1/expose"},
		"data[*].values[*].value":      {"/data/0/values/0/value", "/data/0/values/1/value", "/data/1/values/0/value"},
		"data[9].expose":               nil,
		"":                             {""},
	}
	for raw, want := range cases {
		p, err := Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Places(doc, 10); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want %v", raw, got, want)
		}
	}
	p, _ := Parse("data[*].values[*].value")
	if got := p.Places(doc, 2); len(got) != 2 {
		t.Errorf("the limit bounds a fan-out: %v", got)
	}
	k, _ := Parse("a/b.c~d")
	if got := k.Places(decode(t, `{"a/b":{"c~d":1}}`), 10); !reflect.DeepEqual(got, []string{"/a~1b/c~0d"}) {
		t.Errorf("a key is escaped as RFC 6901 says: %v", got)
	}
}
