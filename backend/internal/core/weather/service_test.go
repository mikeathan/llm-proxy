package weather

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type countingForecaster struct {
	calls atomic.Int32
	err   error
}

func (c *countingForecaster) Forecast(_ context.Context, p Place) (Forecast, error) {
	c.calls.Add(1)
	if c.err != nil {
		return Forecast{}, c.err
	}
	return Forecast{Place: p, Hours: []Hour{{Time: time.Now(), Condition: ConditionClear}}, FetchedAt: time.Now()}, nil
}

// serviceWith builds a service whose only provider is f (the real table is not touched: the spec is looked up by id, so the test swaps the row).
func serviceWith(t *testing.T, set *Settings, key *string, f *countingForecaster, clock *time.Time) *Service {
	t.Helper()
	old := specs
	specs = []Spec{{ID: "t_free", Label: "free", New: func(Opener, string) Forecaster { return f }}, {ID: "t_keyed", Label: "keyed", RequiresKey: true, KeyHelp: "x", New: func(Opener, string) Forecaster { return f }}}
	t.Cleanup(func() { specs = old })
	return NewService(Source{
		Settings: func() Settings { return *set }, Key: func(ID) string { return *key }, Now: func() time.Time { return *clock },
	})
}

func TestServiceStatesBeforeAnythingIsAsked(t *testing.T) {
	now := time.Now()
	set, key, f := &Settings{}, "", &countingForecaster{}
	s := serviceWith(t, set, &key, f, &now)
	if err := s.State(); !errors.Is(err, ErrNotSetUp) {
		t.Fatalf("nothing chosen: %v", err)
	}
	set.Provider, set.Place = "t_keyed", Place{Name: "x", Latitude: 51.5, Longitude: -0.1}
	if err := s.State(); !errors.Is(err, ErrNoKey) {
		t.Fatalf("a keyed service with no key: %v", err)
	}
	if _, err := s.Forecast(context.Background(), false); !errors.Is(err, ErrNoKey) || f.calls.Load() != 0 {
		t.Fatalf("no key reaches nothing: %v, %d calls", err, f.calls.Load())
	}
	key = "k"
	if err := s.State(); err != nil {
		t.Fatalf("ready: %v", err)
	}
	set.Place = Place{} // the origin is the unset value
	if _, err := s.Forecast(context.Background(), false); !errors.Is(err, ErrNotSetUp) {
		t.Fatalf("an unset place: %v", err)
	}
}

func TestServiceReusesARecentReadAndSkipsTheCacheOnRequest(t *testing.T) {
	now := time.Now()
	set, key, f := &Settings{Provider: "t_free", Place: Place{Name: "x", Latitude: 51.49, Longitude: -0.11}}, "", &countingForecaster{}
	s := serviceWith(t, set, &key, f, &now)
	for i := 0; i < 3; i++ {
		if _, err := s.Forecast(context.Background(), false); err != nil {
			t.Fatal(err)
		}
	}
	if f.calls.Load() != 1 {
		t.Fatalf("three reads inside the time limit made %d calls", f.calls.Load())
	}
	if _, err := s.Forecast(context.Background(), true); err != nil || f.calls.Load() != 2 {
		t.Fatalf("a fresh read asks again: %v, %d", err, f.calls.Load())
	}
	now = now.Add(cacheFor + time.Minute)
	if _, err := s.Forecast(context.Background(), false); err != nil || f.calls.Load() != 3 {
		t.Fatalf("an old read is refreshed: %v, %d", err, f.calls.Load())
	}
	set.Place = Place{Name: "y", Latitude: 53.5, Longitude: -2.2}
	if _, err := s.Forecast(context.Background(), false); err != nil || f.calls.Load() != 4 {
		t.Fatalf("another place is another read: %v, %d", err, f.calls.Load())
	}
}

func TestServiceServesTheLastGoodForecastWhenARefreshFailsButNeverForARefusedKey(t *testing.T) {
	now := time.Now()
	set, key, f := &Settings{Provider: "t_keyed", Place: Place{Name: "x", Latitude: 51.5, Longitude: -0.1}}, "k", &countingForecaster{}
	s := serviceWith(t, set, &key, f, &now)
	if _, err := s.Forecast(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	f.err = errors.Join(ErrUnavailable, errors.New("down"))
	now = now.Add(2 * time.Hour)
	res, err := s.Forecast(context.Background(), false)
	if err != nil || !res.Stale || res.Age != 2*time.Hour || !strings.Contains(res.Problem, "down") || len(res.Forecast.Hours) != 1 {
		t.Fatalf("the last good one, marked stale with its age and why: %+v, %v", res, err)
	}
	now = now.Add(staleFor)
	if _, err := s.Forecast(context.Background(), false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("one older than staleFor is dropped: %v", err)
	}
	now = now.Add(-staleFor)
	f.err = ErrCredential
	if _, err := s.Forecast(context.Background(), false); !errors.Is(err, ErrCredential) {
		t.Fatalf("a refused key is always an error: %v", err)
	}
}
