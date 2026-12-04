package units

import "testing"

func TestFormat(t *testing.T) {
	cases := []struct {
		n    float64
		unit string
		want string
	}{
		{57428160000, "ticks", "1h 35m"}, // Jellyfin: 95 min 42.8 s
		{53934080000, "ticks", "1h 29m"},
		{45, "s", "45s"},
		{1740, "s", "29m"},
		{1794, "s", "29m 54s"},
		{3600, "s", "1h"},
		{90000, "s", "1d 1h"},
		{0.25, "s", "250ms"},
		{5, "min", "5m"},
		{90, "min", "1h 30m"},
		{1500, "ms", "2s"},
		{-45, "s", "-45s"},
		{4700000000, "B", "4.7 GB"},
		{512, "B", "512 B"},
		{1500, "B", "1.5 KB"},
		{2e12, "bytes", "2 TB"},
		{3, "GB", "3 GB"},
	}
	for _, c := range cases {
		if got, ok := Format(c.n, c.unit); !ok || got != c.want {
			t.Errorf("Format(%v, %q) = %q %v, want %q", c.n, c.unit, got, ok, c.want)
		}
	}
	for _, other := range []string{"", "°C", "%", "films"} {
		if _, ok := Format(7, other); ok {
			t.Errorf("%q is not a unit it knows", other)
		}
	}
}

func TestBaseAndToBase(t *testing.T) {
	if Base("ticks") != "s" || Base("MB") != "B" || Base("°C") != "°C" || Base("") != "" {
		t.Error("base units")
	}
	if got := ToBase(600000000, "ticks"); got < 59.999999 || got > 60.000001 {
		t.Errorf("a minute of ticks = %v s", got)
	}
	if ToBase(7, "films") != 7 || ToBase(2, "KB") != 2000 {
		t.Error("to base")
	}
}
