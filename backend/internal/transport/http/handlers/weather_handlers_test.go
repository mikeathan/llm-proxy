package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"llm-proxy/internal/core/weather"
)

type fakeWeather struct {
	places   []weather.Place
	searchEr error
	res      weather.Result
	err      error
	fresh    bool
	seenText string
}

func (f *fakeWeather) Search(_ context.Context, text string) ([]weather.Place, error) {
	f.seenText = text
	return f.places, f.searchEr
}

func (f *fakeWeather) Forecast(_ context.Context, fresh bool) (weather.Result, error) {
	f.fresh = fresh
	return f.res, f.err
}

func decodeJSONMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("%v: %s", err, rec.Body.String())
	}
	return m
}

func TestWeatherSearchPassesTheTextAndListsPlaces(t *testing.T) {
	f := &fakeWeather{places: []weather.Place{{Name: "Cardiff, Wales", Latitude: 51.5, Longitude: -3.2}}}
	h := NewWeatherHandlers(f)
	rec := httptest.NewRecorder()
	h.Search(rec, httptest.NewRequest(http.MethodGet, "/admin/api/weather/search?q=%20Cardiff%20", nil))
	got := decodeJSONMap(t, rec)["places"].([]any)
	if rec.Code != 200 || f.seenText != "Cardiff" || len(got) != 1 || got[0].(map[string]any)["name"] != "Cardiff, Wales" {
		t.Fatalf("%d %v seen %q", rec.Code, got, f.seenText)
	}
	rec = httptest.NewRecorder()
	h.Search(rec, httptest.NewRequest(http.MethodGet, "/admin/api/weather/search?q=%20", nil))
	if rec.Code != http.StatusBadRequest || f.seenText != "Cardiff" {
		t.Errorf("an empty search is refused before anything is sent: %d", rec.Code)
	}
	f.searchEr = errors.Join(weather.ErrUnavailable, errors.New("down"))
	rec = httptest.NewRecorder()
	h.Search(rec, httptest.NewRequest(http.MethodGet, "/admin/api/weather/search?q=x", nil))
	if rec.Code != http.StatusBadGateway {
		t.Errorf("an unreachable geocoder is a 502: %d", rec.Code)
	}
}

func TestWeatherTestShowsTheNextHoursFreshAndSaysWhyWhenItCannot(t *testing.T) {
	now := time.Date(2026, 11, 28, 7, 20, 0, 0, time.UTC)
	temp := 11.0
	var hours []weather.Hour
	for i := 0; i < 10; i++ {
		hours = append(hours, weather.Hour{Time: time.Date(2026, 11, 28, 7+i, 0, 0, 0, time.UTC), Condition: weather.ConditionRain, Temperature: &temp})
	}
	f := &fakeWeather{res: weather.Result{Forecast: weather.Forecast{Place: weather.Place{Name: "Bristol"}, Hours: hours, Attribution: "Weather data by X."}}}
	h := &WeatherHandlers{weather: f, now: func() time.Time { return now }}
	rec := httptest.NewRecorder()
	h.Test(rec, httptest.NewRequest(http.MethodPost, "/admin/api/weather/test", nil))
	m := decodeJSONMap(t, rec)
	got := m["hours"].([]any)
	if !f.fresh || m["ok"] != true || len(got) != 6 || got[0].(map[string]any)["time"] != "2026-11-28T08:00:00Z" || m["attribution"] != "Weather data by X." {
		t.Fatalf("a fresh read, six hours from the next one: %v", m)
	}
	for err, state := range map[error]string{
		weather.ErrNotSetUp: "not_set_up", weather.ErrNoKey: "no_key", weather.ErrCredential: "key_refused", weather.ErrUnavailable: "unavailable",
	} {
		f.err = err
		rec = httptest.NewRecorder()
		h.Test(rec, httptest.NewRequest(http.MethodPost, "/admin/api/weather/test", nil))
		m = decodeJSONMap(t, rec)
		if rec.Code != 200 || m["ok"] != false || m["state"] != state || m["problem"] == "" {
			t.Errorf("%v: %d %v", err, rec.Code, m)
		}
	}
}

// The card reads the service's cache (never a forced fetch), and says each missing-forecast state in the one set of words.
func TestWeatherCurrentReadsTheCacheAndSaysWhyThereIsNone(t *testing.T) {
	f := &fakeWeather{res: weather.Result{Forecast: weather.Forecast{Place: weather.Place{Name: "Home"}, Attribution: "Open-Meteo"}}}
	h := NewWeatherHandlers(f)
	h.now = func() time.Time { return time.Date(2026, 12, 5, 7, 0, 0, 0, time.UTC) }
	rec := httptest.NewRecorder()
	h.Current(rec, httptest.NewRequest(http.MethodGet, "/admin/api/weather", nil))
	got := decodeJSONMap(t, rec)
	if rec.Code != 200 || f.fresh || got["state"] != "ok" || got["place"] != "Home" {
		t.Fatalf("%d fresh=%v %v", rec.Code, f.fresh, got)
	}
	for err, state := range map[error]string{weather.ErrNotSetUp: "not_set_up", weather.ErrNoKey: "no_key", weather.ErrCredential: "key_refused", errors.New("boom"): "unavailable"} {
		f.err = err
		rec = httptest.NewRecorder()
		h.Current(rec, httptest.NewRequest(http.MethodGet, "/admin/api/weather", nil))
		got = decodeJSONMap(t, rec)
		if rec.Code != 200 || got["state"] != state || got["problem"] == "" || got["place"] != nil {
			t.Errorf("%v: %d %v", err, rec.Code, got)
		}
	}
}
