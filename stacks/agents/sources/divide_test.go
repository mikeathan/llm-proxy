package sources

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
)

// ticks is a .NET tick count of 95 minutes 42.816 seconds, as Jellyfin gives RunTimeTicks (vertex, 2026-12-04).
const ticks = 57428160000

func TestScaled(t *testing.T) {
	cases := []struct {
		name   string
		in     any
		divide float64
		want   any
	}{
		{"ticks to minutes", float64(ticks), 600000000, 95.7136},
		{"no scale", float64(7), 0, float64(7)},
		{"a negative divide is no scale", float64(7), -2, float64(7)},
		{"text passes through", "7", 10, "7"},
		{"null passes through", nil, 10, nil},
		{"yes/no passes through", true, 10, true},
		{"each number of a list", []any{float64(10), "x", float64(20)}, 10, []any{float64(1), "x", float64(2)}},
		{"no float noise", float64(1), 3, 0.333333333},
		{"a small result keeps its digits", float64(1234), 1e9, 1.234e-06},
	}
	for _, c := range cases {
		got := scaled(c.in, c.divide)
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(c.want)
		if string(a) != string(b) {
			t.Errorf("%s: scaled(%v, %v) = %s, want %s", c.name, c.in, c.divide, a, b)
		}
	}
}

func TestPickValue_DividesWhatThePathFinds(t *testing.T) {
	body := map[string]any{"RunTimeTicks": float64(ticks), "Name": "Alien"}
	v := pickValue(body, Field{Label: "Runtime", Path: "RunTimeTicks", Unit: "min", Divide: 600000000})
	if v.Value != 95.7136 || v.Unit != "min" || v.Missing {
		t.Errorf("value = %+v", v)
	}
	if n := pickValue(body, Field{Label: "Name", Path: "Name", Divide: 10}); n.Value != "Alien" {
		t.Errorf("text is not divided: %+v", n)
	}
}

func TestBuildRows_DividesEachItemsValue(t *testing.T) {
	body := map[string]any{"Items": []any{
		map[string]any{"Name": "A", "RunTimeTicks": float64(ticks)},
		map[string]any{"Name": "B"},
	}}
	fields := []Field{{Label: "Title", Path: "Items[*].Name"}, {Label: "Runtime", Path: "Items[*].RunTimeTicks", Unit: "min", Divide: 600000000}}
	values := []Value{pickValue(body, fields[0]), pickValue(body, fields[1])}
	set := buildRows(body, fields, values)
	if set == nil {
		t.Fatal("no rows")
	}
	out, _ := json.Marshal(set.Items)
	if string(out) != `[{"Title":"A","Runtime":95.7136},{"Title":"B","Runtime":null}]` {
		t.Errorf("rows = %s", out)
	}
	if set.Units["Runtime"] != "min" {
		t.Errorf("units = %v", set.Units)
	}
}

func TestSource_DivideSurvivesNormalizeAndSaving(t *testing.T) {
	s := Source{Name: "jf", URL: "http://192.168.50.10:8096", Enabled: true, Reads: []Read{{Name: "movies", Path: "/m", Fields: []Field{
		{Label: " Runtime ", Path: " Items[*].RunTimeTicks ", Unit: " min ", Divide: 600000000},
	}}}}.Normalize()
	if f := s.Reads[0].Fields[0]; f.Divide != 600000000 || f.Unit != "min" || f.Label != "Runtime" {
		t.Fatalf("normalize dropped it: %+v", f)
	}
	raw, _ := json.Marshal(s)
	var back Source
	if err := json.Unmarshal(raw, &back); err != nil || back.Reads[0].Fields[0].Divide != 600000000 {
		t.Fatalf("round trip: %v %s", err, raw)
	}
}

func TestSource_ADivideBelowOrAtZeroOrNotANumberIsRefusedOnlyWhenWrong(t *testing.T) {
	mk := func(d float64) Source {
		return Source{Name: "jf", URL: "http://192.168.50.10:8096", Enabled: true, Reads: []Read{{Name: "m", Path: "/m", Fields: []Field{{Label: "R", Path: "a", Divide: d}}}}}.Normalize()
	}
	for _, bad := range []float64{-1, math.NaN(), math.Inf(1)} {
		if err := mk(bad).Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("divide %v should be refused: %v", bad, err)
		}
	}
	for _, ok := range []float64{0, 1, 600000000} {
		if err := mk(ok).Validate(); err != nil {
			t.Errorf("divide %v should be accepted: %v", ok, err)
		}
	}
}
