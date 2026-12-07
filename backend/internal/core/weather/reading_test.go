package weather

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func ptr(v float64) *float64 { return &v }

func TestStateOf_KeepsTheStatesApart(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want State
	}{
		{nil, StateOK},
		{ErrNotSetUp, StateNotSetUp},
		{ErrNoKey, StateNoKey},
		{ErrCredential, StateKeyRefuse},
		{fmt.Errorf("%w: dns failed", ErrUnavailable), StateOffline},
		{errors.New("boom"), StateOffline},
	} {
		if got := StateOf(tc.err); got != tc.want {
			t.Errorf("StateOf(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

// A failure's words are fixed: what a service said (which can hold an address or a key fragment) never reaches a card or a model.
func TestRead_AFailureCarriesFixedWordsNotTheServicesText(t *testing.T) {
	r := Read(Result{}, fmt.Errorf("%w: GET https://api.example/?key=SECRET failed", ErrUnavailable), time.Now(), 6)
	if r.State != StateOffline || r.Problem != StateOffline.Words() || len(r.Hours) != 0 {
		t.Fatalf("reading = %+v", r)
	}
	if r.Problem == "" || strings.Contains(r.Problem, "SECRET") || strings.Contains(r.Problem, "example") {
		t.Errorf("problem leaks the service's text: %q", r.Problem)
	}
	if got := Read(Result{}, ErrNotSetUp, time.Now(), 6); got.State != StateNotSetUp || got.Problem == "" {
		t.Errorf("not set up must say so in words: %+v", got)
	}
}

func TestRead_BoundsHoursAndDaysAndKeepsUnknownUnknown(t *testing.T) {
	now := time.Date(2026, 12, 5, 7, 20, 0, 0, time.UTC)
	f := Forecast{Place: Place{Name: "Home"}, Attribution: "Open-Meteo"}
	for i := range 30 {
		h := Hour{Time: time.Date(2026, 12, 5, 8+i, 0, 0, 0, time.UTC), Condition: ConditionRain}
		if i == 0 {
			h.Temperature = ptr(0) // a measured zero is kept
		}
		f.Hours = append(f.Hours, h)
	}
	for i := range 9 {
		f.Days = append(f.Days, Day{Date: fmt.Sprintf("2026-12-%02d", 5+i), Condition: ConditionCloudy})
	}
	r := Read(Result{Forecast: f}, nil, now, 6)
	if len(r.Hours) != 6 || len(r.Days) != MaxDays || r.Hours[0].Time.Hour() != 8 {
		t.Fatalf("hours %d days %d first %v", len(r.Hours), len(r.Days), r.Hours[0].Time)
	}
	if r.Hours[0].Temp == nil || *r.Hours[0].Temp != 0 || r.Hours[1].Temp != nil {
		t.Errorf("zero must stay zero and a missing value must stay missing: %+v %+v", r.Hours[0], r.Hours[1])
	}
	if r.Place != "Home" || r.Attribution != "Open-Meteo" || r.Stale {
		t.Errorf("reading = %+v", r)
	}
}

func TestRead_SaysWhenItIsTheLastGoodReading(t *testing.T) {
	r := Read(Result{Forecast: Forecast{}, Stale: true, Age: 95 * time.Minute, Problem: "x"}, nil, time.Now(), 6)
	if !r.Stale || r.AgeMinutes != 95 {
		t.Errorf("reading = %+v", r)
	}
}

func TestRead_CarriesNightForTheCardsArt(t *testing.T) {
	now := time.Date(2026, 12, 5, 22, 20, 0, 0, time.UTC)
	f := Forecast{Place: Place{Name: "Home"}, Hours: []Hour{{Time: now.Add(time.Hour), Condition: ConditionClear, Night: true}, {Time: now.Add(2 * time.Hour), Condition: ConditionClear}}}
	r := Read(Result{Forecast: f}, nil, now, 2)
	if len(r.Hours) != 2 || !r.Hours[0].Night || r.Hours[1].Night {
		t.Fatalf("night must follow its hour: %+v", r.Hours)
	}
}
