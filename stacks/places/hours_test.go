package places

import (
	"testing"
	"time"
)

// 2026-12-23 is a Wednesday.
func wednesday(clock string) time.Time {
	at, err := time.Parse("2006-01-02 15:04", "2026-12-23 "+clock)
	if err != nil {
		panic(err)
	}
	return at
}

func TestHours_SayWhatIsPublished(t *testing.T) {
	for _, c := range []struct {
		hours, clock string
		open         bool
		until        string
	}{
		{"24/7", "03:00", true, ""},
		{"Mo-Fr 09:00-17:00", "12:00", true, "17:00"},
		{"Mo-Fr 09:00-17:00", "08:59", false, "09:00"},
		{"Mo-Fr 09:00-17:00", "17:00", false, "Thu 09:00"},
		{"Mo-Fr 09:00-12:00,13:00-17:00; Sa 10:00-14:00", "12:30", false, "13:00"},
		{"Mo-Fr 09:00-12:00, 13:00-17:00", "14:00", true, "17:00"},
		{"Mo-Tu 09:00-17:00, Sa 10:00-14:00", "12:00", false, "Sat 10:00"},
		{"Sa-Th 10:00-17:00; Fr 10:00-20:30", "11:00", true, "17:00"},
		{"Fr-Mo 10:00-17:00", "11:00", false, "Fri 10:00"},
		{"Mo-Su 18:00-02:00", "01:00", true, "02:00"},
		{"Mo-Su 18:00-02:00", "23:00", true, "Thu 02:00"},
		{"Mo-Su 18:00-26:00", "02:30", false, "18:00"},
		{"Tu 20:00-02:00", "01:30", true, "02:00"},
		{"09:00-17:00; We off", "12:00", false, "Thu 09:00"},
		{"Mo-Su,PH 09:00-17:00", "12:00", true, "17:00"},
		{"Mo-Su 09:00-17:00; PH off", "12:00", true, "17:00"},
		{"Apr-Oct 09:00-17:00", "12:00", false, ""},
		{"Nov-Feb: Mo-Su 10:00-16:00; Mar-Oct: Mo-Su 09:00-18:00", "09:30", false, "10:00"},
		{"09:30-23:45; Jun 21-Sep 02: 09:00-00:45; Jul 14,Jul 15 off", "23:50", false, "Thu 09:30"},
		{"Mo-Su 09:00-17:00; Dec 23 off", "12:00", false, "Thu 09:00"},
		{"Mo-Su 00:00-24:00", "12:00", true, ""},
	} {
		h, ok := parseHours(c.hours)
		if !ok {
			t.Errorf("%q is not understood", c.hours)
			continue
		}
		if got := h.at(wednesday(c.clock)); got.Open != c.open || got.Until != c.until {
			t.Errorf("%q at %s: %+v, want %v %q", c.hours, c.clock, got, c.open, c.until)
		}
	}
}

func TestHours_WhatIsNotUnderstoodGivesNoAnswer(t *testing.T) {
	for _, s := range []string{"", "sunrise-sunset", "Mo-Fr 09:00+", "by appointment", `Mo-Fr 09:00-17:00 "ring the bell"`, "Mo[1] 10:00-12:00", "week 1-20 Mo 10:00-12:00", "Mo-Fr 25:00-26:00", "Mo-Fr 9-17", "PH off", "2026 Mo 10:00-12:00", "Mo-Fr"} {
		if _, ok := parseHours(s); ok {
			t.Errorf("%q passes for understood", s)
		}
	}
}

func FuzzParseHours(f *testing.F) {
	f.Add("Mo-Fr 09:00-12:00,13:00-17:00; Sa 10:00-14:00; PH off")
	f.Add("Jun 21-Sep 02: 09:00-00:45")
	f.Fuzz(func(t *testing.T, s string) {
		if h, ok := parseHours(s); ok {
			h.at(wednesday("12:00"))
		}
	})
}

func TestZoneOf_IsUnknownRatherThanWrong(t *testing.T) {
	if z := zoneOf("fr", tower, nil); z == nil || z.String() != "Europe/Paris" {
		t.Errorf("%v", z)
	}
	if z := zoneOf("us", Point{Lat: 40.7, Lon: -74}, nil); z != nil {
		t.Errorf("a country with many zones: %v", z)
	}
	if z := zoneOf("fr", Point{Lat: 16.2, Lon: -61.5}, nil); z != nil {
		t.Errorf("an island far from its country: %v", z)
	}
	if z := zoneOf("us", Point{Lat: 40.7, Lon: -74}, &Point{Lat: 40.8, Lon: -74.1}); z != time.Local {
		t.Errorf("near the owner it is their clock: %v", z)
	}
}
