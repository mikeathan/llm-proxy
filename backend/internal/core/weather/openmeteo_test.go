package weather

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A forecast as Open-Meteo answers with timeformat=unixtime: 2026-11-27 06:00 UTC onward, hourly, in columns. The temperature of the 3rd hour is null and the 4th is absurd.
const forecastBody = `{"utc_offset_seconds":0,"timezone":"Europe/London",
"hourly":{"time":[1795932000,1795935600,1795939200,1795942800,1795946400,1795950000],
 "temperature_2m":[9.5,10.1,null,500,12.0,12.4],
 "weather_code":[3,3,61,95,999,0],
 "precipitation_probability":[5,10,60,80,null,0],
 "wind_speed_10m":[11,12,15,18,9,8]},
"daily":{"time":[1795910400,1795996800],
 "temperature_2m_max":[14.2,11],"temperature_2m_min":[8.9,null],
 "weather_code":[61,3],"precipitation_probability_max":[60,20],
 "sunrise":[1795937520,1796023980],"sunset":[1795968060,1796054400]}}`

func serve(t *testing.T, status int, body string, seen *url.URL) *OpenMeteo {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			*seen = *r.URL
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return &OpenMeteo{Opener: clientOpener{srv.Client()}, ForecastURL: srv.URL, GeocodeURL: srv.URL}
}

// clientOpener is the tests' Opener: a plain client talking to a test server. The app's own is NetworkTools (app/weather.go).
type clientOpener struct{ c *http.Client }

func (o clientOpener) Open(ctx context.Context, r Request) (*http.Response, error) {
	u := r.URL
	if len(r.Secret) > 0 {
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + r.Secret.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range r.Header {
		req.Header.Set(k, v)
	}
	resp, err := o.c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, &StatusError{Code: resp.StatusCode}
	}
	return resp, nil
}

func TestPlaceIsRoundedToATenthOfADegree(t *testing.T) {
	p := Place{Name: "London", Latitude: 51.50735, Longitude: -0.12776}.Rounded()
	if p.Latitude != 51.5 || p.Longitude != -0.1 {
		t.Fatalf("rounded = %v, %v; want 51.5, -0.1 (about 10 km, all that is ever sent)", p.Latitude, p.Longitude)
	}
}

func TestForecastAsksForOnlyWhatTheBriefShows(t *testing.T) {
	var seen url.URL
	om := serve(t, 200, forecastBody, &seen)
	if _, err := om.Forecast(context.Background(), Place{Name: "London", Latitude: 51.50735, Longitude: -0.12776}); err != nil {
		t.Fatal(err)
	}
	q := seen.Query()
	if seen.Path != "/v1/forecast" || q.Get("latitude") != "51.5" || q.Get("longitude") != "-0.1" || q.Get("timeformat") != "unixtime" || q.Get("timezone") != "auto" || q.Get("forecast_days") != "2" {
		t.Fatalf("request = %s", seen.String())
	}
	if strings.Contains(seen.RawQuery, "London") {
		t.Fatalf("the place's name must never be sent: %s", seen.RawQuery)
	}
}

func TestForecastMapsConditionsAndKeepsGapsAsGapsNotZeros(t *testing.T) {
	om := serve(t, 200, forecastBody, nil)
	f, err := om.Forecast(context.Background(), Place{Name: "London", Latitude: 51.5, Longitude: -0.1})
	if err != nil {
		t.Fatal(err)
	}
	if f.Timezone != "Europe/London" || len(f.Hours) != 6 || len(f.Days) != 2 || f.Attribution == "" {
		t.Fatalf("forecast = %+v", f)
	}
	want := []Condition{ConditionCloudy, ConditionCloudy, ConditionRain, ConditionThunderstorm, ConditionUnknown, ConditionClear}
	for i, c := range want {
		if f.Hours[i].Condition != c {
			t.Errorf("hour %d condition = %q, want %q", i, f.Hours[i].Condition, c)
		}
	}
	if f.Hours[0].Temperature == nil || *f.Hours[0].Temperature != 9.5 {
		t.Errorf("hour 0 temperature = %v", f.Hours[0].Temperature)
	}
	if f.Hours[2].Temperature != nil {
		t.Errorf("a null temperature must stay unknown, got %v", *f.Hours[2].Temperature)
	}
	if f.Hours[3].Temperature != nil {
		t.Errorf("an impossible temperature (500) must become unknown, got %v", *f.Hours[3].Temperature)
	}
	if f.Hours[4].PrecipitationProbability != nil {
		t.Errorf("a null chance of rain must stay unknown, not 0%%")
	}
	d := f.Days[0]
	if d.High == nil || *d.High != 14.2 || d.Low == nil || *d.Low != 8.9 || d.Sunrise == nil || d.Sunset == nil || d.Condition != ConditionRain {
		t.Errorf("day 0 = %+v", d)
	}
	if f.Days[1].Low != nil {
		t.Errorf("tomorrow's null low must stay unknown")
	}
}

func TestDailyDateAddsTheUTCOffsetBack(t *testing.T) {
	// London in summer: 2026-06-15 begins at 23:00 UTC on the 14th, which Open-Meteo writes as the daily time; with offset 3600 the date is the 15th.
	om := serve(t, 200, `{"utc_offset_seconds":3600,"timezone":"Europe/London",
"hourly":{"time":[1781478000],"weather_code":[0]},
"daily":{"time":[1781478000],"weather_code":[0]}}`, nil)
	f, err := om.Forecast(context.Background(), Place{Latitude: 51.5, Longitude: -0.1})
	if err != nil {
		t.Fatal(err)
	}
	if f.Days[0].Date != "2026-06-15" {
		t.Fatalf("date = %s, want 2026-06-15", f.Days[0].Date)
	}
}

func TestNextHoursStartsAtTheEditionAndStopsAtTheCount(t *testing.T) {
	om := serve(t, 200, forecastBody, nil)
	f, err := om.Forecast(context.Background(), Place{Latitude: 51.5, Longitude: -0.1})
	if err != nil {
		t.Fatal(err)
	}
	from := time.Unix(1795935600, 0).Add(20 * time.Minute) // 07:20: the 07:00 hour has begun, so the next to show is 08:00
	got := f.NextHours(from, 3)
	if len(got) != 3 || !got[0].Time.Equal(time.Unix(1795939200, 0)) || !got[2].Time.Equal(time.Unix(1795946400, 0)) {
		t.Fatalf("next hours = %+v", got)
	}
	if n := len(f.NextHours(from, 50)); n != 4 {
		t.Errorf("only the hours the forecast has can come back (08:00 to 11:00), got %d", n)
	}
	if n := len(f.NextHours(time.Unix(1799999999, 0), 4)); n != 0 {
		t.Errorf("a forecast that has run out returns no hours, got %d", n)
	}
}

func TestForecastFailuresAreUnavailableAndSaySo(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"server error": {500, "boom"},
		"rate limited": {429, `{"reason":"limit"}`},
		"not json":     {200, "<html>"},
		"no hourly":    {200, `{"timezone":"Europe/London","hourly":{"time":[]}}`},
		"bad timezone": {200, `{"timezone":"Nowhere/Land","hourly":{"time":[1795932000],"weather_code":[0]}}`},
		"misaligned":   {200, `{"timezone":"UTC","hourly":{"time":[1795932000,1795935600],"weather_code":[0]}}`},
		"too big":      {200, strings.Repeat("x", maxResponseBytes+1)},
	} {
		t.Run(name, func(t *testing.T) {
			om := serve(t, tc.status, tc.body, nil)
			_, err := om.Forecast(context.Background(), Place{Latitude: 51.5, Longitude: -0.1})
			if !errors.Is(err, ErrUnavailable) {
				t.Fatalf("err = %v, want ErrUnavailable", err)
			}
		})
	}
}

func TestForecastNeverSendsAnythingForAPlaceOutsideTheWorld(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer srv.Close()
	om := &OpenMeteo{Opener: clientOpener{srv.Client()}, ForecastURL: srv.URL, GeocodeURL: srv.URL}
	for _, p := range []Place{{Latitude: 91, Longitude: 0}, {Latitude: 0, Longitude: 181}, {}} {
		if _, err := om.Forecast(context.Background(), p); err == nil {
			t.Errorf("%+v must be refused", p)
		}
	}
	if called {
		t.Error("an invalid place must not reach the network")
	}
}

func TestSearchListsPlacesWithTheirRegionAndRoundedCoordinates(t *testing.T) {
	var seen url.URL
	om := serve(t, 200, `{"results":[
 {"name":"Cardiff","admin1":"Wales","country":"United Kingdom","latitude":51.48,"longitude":-3.18},
 {"name":"Cardiff","admin1":"New South Wales","country":"Australia","latitude":-32.93,"longitude":151.66}]}`, &seen)
	got, err := om.Search(context.Background(), "  Cardiff ")
	if err != nil {
		t.Fatal(err)
	}
	if seen.Path != "/v1/search" || seen.Query().Get("name") != "Cardiff" || seen.Query().Get("count") != "8" {
		t.Fatalf("request = %s", seen.String())
	}
	if len(got) != 2 || got[0].Name != "Cardiff, Wales, United Kingdom" || got[0].Latitude != 51.5 || got[0].Longitude != -3.2 {
		t.Fatalf("places = %+v", got)
	}
	if none, err := serve(t, 200, `{}`, nil).Search(context.Background(), "Nowhereville"); err != nil || len(none) != 0 {
		t.Errorf("no match is an empty list, got %v, %v", none, err)
	}
	if _, err := om.Search(context.Background(), "  "); err == nil {
		t.Error("an empty search must be refused before any call")
	}
}
