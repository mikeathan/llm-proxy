package pick

import (
	"slices"
	"strings"
	"testing"
)

// The shapes nodeherder answered in conv_20261221124521: records named by "expose", the first one silent (values: []), and an integration whose
// fields sit under data.integration.
const attic = `{"status":"success","data":[` +
	`{"expose":"battery_low","values":[]},` +
	`{"expose":"battery","values":[{"value":87,"unit":"%"}]},` +
	`{"expose":"tamper","values":[{"value":false}]},` +
	`{"expose":"linkquality","values":[{"value":112,"unit":"lqi"}]},` +
	`{"expose":"water_leak","values":[{"value":false}]}]}`

const weather = `{"status":"success","data":{"integration":{"continuous":false,"status":"ready","type":"alerts","data":[` +
	`{"kind":"weather_alerts","resource_id":"r1"},{"kind":"weather_alerts","resource_id":"r2"}]}}}`

func reads(t *testing.T, body any, path string) any {
	t.Helper()
	p, err := Parse(path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	v, ok := p.Get(body)
	if !ok {
		t.Fatalf("the suggested path %s reads nothing", path)
	}
	return v
}

func TestHints_ARecordIsFoundByItsNameNotItsPosition(t *testing.T) {
	body := decode(t, attic)
	h := Hints(body, "data[0].values[0].value", "battery", 3)
	if len(h.Paths) == 0 || h.Paths[0] != "data[expose=battery].values[0].value" {
		t.Fatalf("got %+v", h)
	}
	if v := reads(t, body, h.Paths[0]); v != float64(87) {
		t.Errorf("the suggested path reads %v", v)
	}
}

func TestHints_ARecordWithNothingInItSaysSoAndOffersNoOtherValue(t *testing.T) {
	body := decode(t, attic)
	h := Hints(body, "data[0].values[0].value", "battery_low", 3)
	if len(h.Paths) != 0 {
		t.Errorf("a silent record must not send the model to another value: %v", h.Paths)
	}
	if !strings.Contains(h.Stops, "data[expose=battery_low].values") || !strings.Contains(h.Stops, "empty") {
		t.Errorf("it says where the answer is empty: %q", h.Stops)
	}
}

func TestHints_ALabelThatMatchesNoRecordListsTheNames(t *testing.T) {
	h := Hints(decode(t, attic), "data[0].values[0].value", "Battery level", 3)
	for _, want := range []string{"expose", "battery_low", "tamper", "water_leak"} {
		if !strings.Contains(h.Names, want) {
			t.Errorf("the names of the records are missing %q: %q", want, h.Names)
		}
	}
}

func TestHints_APathThatMissesTheObjectSaysWhatIsThereAndFindsTheValue(t *testing.T) {
	body := decode(t, weather)
	h := Hints(body, "data.type", "type", 3)
	if !strings.Contains(h.Stops, "data") || !strings.Contains(h.Stops, "integration") {
		t.Errorf("it says what data holds: %q", h.Stops)
	}
	if !slices.Contains(h.Paths, "data.integration.type") {
		t.Errorf("got %v", h.Paths)
	}
	// A fan-out the model wrote stays a fan-out.
	h = Hints(body, "data.data[*].resource_id", "resources", 3)
	if len(h.Paths) == 0 || h.Paths[0] != "data.integration.data[*].resource_id" {
		t.Fatalf("got %+v", h)
	}
	if got, _ := reads(t, body, h.Paths[0]).([]any); len(got) != 2 {
		t.Errorf("every item is read: %v", got)
	}
}

func TestHints_APathThatReadsSomethingNeedsNoHint(t *testing.T) {
	h := Hints(decode(t, attic), "data[1].values[0].value", "battery", 3)
	if h.Stops != "" || h.Paths != nil || h.Names != "" {
		t.Errorf("%+v", h)
	}
	if got := Hints(decode(t, attic), "data[", "x", 3); got.Stops != "" || got.Paths != nil {
		t.Errorf("a path that does not parse has nothing to say: %+v", got)
	}
}

func TestMisplaced_APositionThatReadsAnotherRecordIsCaught(t *testing.T) {
	body := decode(t, attic)
	got, fix := Misplaced(body, "data[1].values[0].value", "tamper")
	if got != "battery" || fix != "data[expose=tamper].values[0].value" {
		t.Fatalf("got %q %q", got, fix)
	}
	if v := reads(t, body, fix); v != false {
		t.Errorf("the fix reads %v", v)
	}
	if got, _ := Misplaced(body, "data[2].values[0].value", "tamper"); got != "" {
		t.Errorf("a position that is the record is fine: %q", got)
	}
	if got, _ := Misplaced(body, "data[1].values[0].value", "Battery level"); got != "" {
		t.Errorf("no record carries the label, so nothing is certain: %q", got)
	}
	if got, _ := Misplaced(body, "data[expose=tamper].values[0].value", "tamper"); got != "" {
		t.Errorf("a named step is already right: %q", got)
	}
}

func TestHints_BoundedAndKeysAreTheAnswersOwn(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"a":{`)
	for i := 0; i < 40; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`"k` + strings.Repeat("x", i) + `":1`)
	}
	sb.WriteString(`,"bad.key":2,"":3}}`)
	h := Hints(decode(t, sb.String()), "a.zzz", "z", 2)
	if n := strings.Count(h.Stops, "k"); n > 40 || len(h.Stops) > 400 {
		t.Errorf("the keys are not bounded: %d bytes %q", len(h.Stops), h.Stops)
	}
	if strings.Contains(h.Stops, "bad.key") {
		t.Errorf("a key the grammar cannot name is not offered: %q", h.Stops)
	}
}

// A record that holds nothing is never swapped for the value of another one, wherever it sits in the list: Similar enters a list at its first item
// only, so with the silent record second it would offer the first record's reading as if it were the silent one's.
func TestHints_ASilentRecordAfterAFilledOneIsNotRedirectedToTheFilledOne(t *testing.T) {
	body := decode(t, `{"data":[{"expose":"battery_low","values":[{"value":false}]},{"expose":"battery","values":[]}]}`)
	h := Hints(body, "data[1].values[0].value", "battery", 3)
	if len(h.Paths) != 0 || !strings.Contains(h.Stops, "empty") {
		t.Fatalf("%+v", h)
	}
	// A path that stops at the top is not answered with a value from another place that happens to end the same way.
	w := decode(t, weather)
	h = Hints(w, "data.status", "status", 3)
	if !slices.Equal(h.Paths, []string{"data.integration.status"}) {
		t.Errorf("only a path that extends what resolves is offered, not the envelope's own status: %v", h.Paths)
	}
}

func TestMisplaced_OnlyAKeyThatNamesRecordsCounts(t *testing.T) {
	body := decode(t, `{"data":[{"zone":"a","v":1},{"zone":"b","v":2}]}`)
	if got, _ := Misplaced(body, "data[0].v", "b"); got != "" {
		t.Errorf("an arbitrary text key is not a name, so a label matching it proves nothing: %q", got)
	}
}
