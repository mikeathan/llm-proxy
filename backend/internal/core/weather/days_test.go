package weather

import (
	"testing"
	"time"
)

// The Met Office starts its days with yesterday, and a place's day is not UTC's.
func TestDaysFrom_StartsWithThePlacesOwnDay(t *testing.T) {
	f := Forecast{Timezone: "Pacific/Auckland", Days: []Day{{Date: "2026-12-24"}, {Date: "2026-12-25"}, {Date: "2026-12-26"}}}
	if got := f.DaysFrom(time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC)); len(got) != 2 || got[0].Date != "2026-12-25" {
		t.Errorf("days = %+v", got)
	}
}

func TestSunTimes_AgreeWithAnAlmanacWithinAFewMinutes(t *testing.T) {
	for _, c := range []struct {
		name      string
		p         Place
		day       string
		rise, set string // UTC; empty when the sun does neither
	}{
		{"London in winter", Place{Latitude: 51.5, Longitude: -0.1}, "2026-12-24", "2026-12-24T08:05", "2026-12-24T15:56"},
		{"London in summer", Place{Latitude: 51.5, Longitude: -0.1}, "2026-06-21", "2026-06-21T03:43", "2026-06-21T20:21"},
		{"Sydney", Place{Latitude: -33.9, Longitude: 151.2}, "2026-12-24", "2026-12-23T18:43", "2026-12-24T09:06"},
		{"polar night", Place{Latitude: 78.2, Longitude: 15.6}, "2026-12-24", "", ""},
	} {
		day, _ := time.Parse(time.DateOnly, c.day)
		rise, set := sunTimes(day, c.p)
		for _, x := range []struct {
			got  *time.Time
			want string
		}{{rise, c.rise}, {set, c.set}} {
			if x.want == "" {
				if x.got != nil {
					t.Errorf("%s: got %v, want none", c.name, x.got)
				}
				continue
			}
			want, _ := time.Parse("2006-01-02T15:04", x.want)
			if x.got == nil || x.got.Sub(want).Abs() > 5*time.Minute {
				t.Errorf("%s: got %v, want about %v", c.name, x.got, want)
			}
		}
	}
}
