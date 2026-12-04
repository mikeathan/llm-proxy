package pick

import (
	"slices"
	"testing"
)

func TestSimilar_ARightPathEndingTheSameWayComesFirstAndWorks(t *testing.T) {
	body := decode(t, nodeherder)
	got := Similar(body, "values[0].value", 5)
	if len(got) == 0 || got[0] != "data[0].values[0].value" {
		t.Fatalf("got %v", got)
	}
	p, err := Parse(got[0])
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := p.Get(body); !ok || v != float64(9.1) {
		t.Errorf("the suggested path does not read the value: %v %v", v, ok)
	}
}

func TestSimilar_OnlyPathsEndingTheSameWayAndBounded(t *testing.T) {
	body := decode(t, nodeherder)
	if got := Similar(body, "reading", 3); got != nil {
		t.Errorf("no value is called reading, so nothing is offered: %v", got)
	}
	if got := Similar(body, "x.unit", 1); len(got) != 1 || got[0] != "data[0].values[0].unit" {
		t.Errorf("bounded to the limit: %v", got)
	}
	if Similar(body, "x", 0) != nil || Similar("plain text", "x", 3) != nil || Similar(body, "", 3) != nil {
		t.Error("nothing to suggest should be nil")
	}
	empty := decode(t, `{"status":"success","data":[{"expose":"power","values":[]}]}`)
	if got := Similar(empty, "data[0].values[0].value", 5); got != nil {
		t.Errorf("an answer that is empty on purpose must not send the model to another value: %v", got)
	}
}

func TestSimilar_SkipsKeysThePickerRefusesAndLongKeys(t *testing.T) {
	body := decode(t, `{"a.b":1,"ok":2,"x":{"ok":4},"averyveryveryveryveryveryveryveryveryverylongkey":3}`)
	got := Similar(body, "ok", 5)
	if !slices.Equal(got, []string{"ok", "x.ok"}) { // "a.b" and the long key are skipped, "x.ok" matches
		t.Errorf("got %v", got)
	}
}

func TestLastKey(t *testing.T) {
	for in, want := range map[string]string{"a.b[0].c": "c", "a.b[0]": "b", "value": "value", "": "", "x[*]": "x"} {
		if got := lastKey(in); got != want {
			t.Errorf("lastKey(%q) = %q, want %q", in, got, want)
		}
	}
}
