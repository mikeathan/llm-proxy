package sources

import (
	"encoding/json"
	"testing"
)

// ticks is a .NET tick count of 95 minutes 42.816 seconds, as Jellyfin gives RunTimeTicks (vertex, 2026-12-04).
const ticks = 57428160000

func TestInBase(t *testing.T) {
	cases := []struct {
		name string
		in   any
		unit string
		want any
	}{
		{"ticks to seconds", float64(ticks), "ticks", 5742.816},
		{"minutes to seconds", float64(2), "min", float64(120)},
		{"megabytes to bytes", float64(3), "MB", float64(3000000)},
		{"an unknown unit is a label", float64(7), "films", float64(7)},
		{"no unit", float64(7), "", float64(7)},
		{"text passes through", "7", "s", "7"},
		{"null passes through", nil, "s", nil},
		{"yes/no passes through", true, "s", true},
		{"each number of a list", []any{float64(1), "x", float64(2)}, "min", []any{float64(60), "x", float64(120)}},
	}
	for _, c := range cases {
		a, _ := json.Marshal(inBase(c.in, c.unit))
		b, _ := json.Marshal(c.want)
		if string(a) != string(b) {
			t.Errorf("%s: inBase(%v, %q) = %s, want %s", c.name, c.in, c.unit, a, b)
		}
	}
}

func TestPickValue_ReadsATimeInSecondsAndSaysSo(t *testing.T) {
	body := map[string]any{"RunTimeTicks": float64(ticks), "Name": "Alien"}
	v := pickValue(body, Field{Label: "Runtime", Path: "RunTimeTicks", Unit: "ticks"})
	if v.Value != 5742.816 || v.Unit != "s" || v.Missing {
		t.Errorf("value = %+v", v)
	}
	if n := pickValue(body, Field{Label: "Name", Path: "Name", Unit: "ticks"}); n.Value != "Alien" {
		t.Errorf("text is not converted: %+v", n)
	}
	if c := pickValue(map[string]any{"T": float64(21)}, Field{Label: "Temp", Path: "T", Unit: "°C"}); c.Value != float64(21) || c.Unit != "°C" {
		t.Errorf("another unit is only a label: %+v", c)
	}
}

func TestBuildRows_ReadsEachItemInSeconds(t *testing.T) {
	body := map[string]any{"Items": []any{
		map[string]any{"Name": "A", "RunTimeTicks": float64(ticks)},
		map[string]any{"Name": "B"},
	}}
	fields := []Field{{Label: "Title", Path: "Items[*].Name"}, {Label: "Runtime", Path: "Items[*].RunTimeTicks", Unit: "ticks"}}
	values := []Value{pickValue(body, fields[0]), pickValue(body, fields[1])}
	set := buildRows(body, fields, values)
	if set == nil {
		t.Fatal("no rows")
	}
	out, _ := json.Marshal(set.Items)
	if string(out) != `[{"Title":"A","Runtime":5742.816},{"Title":"B","Runtime":null}]` {
		t.Errorf("rows = %s", out)
	}
	if set.Units["Runtime"] != "s" {
		t.Errorf("units = %v", set.Units)
	}
}
