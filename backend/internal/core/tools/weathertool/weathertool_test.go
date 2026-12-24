package weathertool

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/weather"
)

type fake struct {
	res weather.Result
	err error
}

func (f fake) Forecast(context.Context, bool) (weather.Result, error) { return f.res, f.err }

func temp(v float64) *float64 { return &v }

func forecast() weather.Forecast {
	f := weather.Forecast{Place: weather.Place{Name: "Cardiff, Wales", Latitude: 51.5, Longitude: -3.2}, Attribution: "Open-Meteo"}
	for i := range 30 {
		f.Hours = append(f.Hours, weather.Hour{Time: time.Date(2026, 12, 5, 8+i, 0, 0, 0, time.UTC), Condition: weather.ConditionShowers, Temperature: temp(7)})
	}
	f.Days = []weather.Day{{Date: "2026-12-05", Condition: weather.ConditionCloudy, High: temp(9), Low: temp(3)}}
	return f
}

var now = time.Date(2026, 12, 5, 7, 20, 0, 0, time.UTC)

func TestAnswer_GivesTheForecastWithoutTheOwnersPlace(t *testing.T) {
	got, err := answer(t.Context(), fake{res: weather.Result{Forecast: forecast()}}, now, args{Hours: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"showers", "\"high\": 9", "Source: Open-Meteo", "saved place"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	for _, leak := range []string{"Cardiff", "51.5", "-3.2", "latitude"} {
		if strings.Contains(got, leak) {
			t.Errorf("the owner's location (%q) must not reach the model:\n%s", leak, got)
		}
	}
	if n := strings.Count(got, "\"condition\": \"showers\""); n != 3 {
		t.Errorf("asked for 3 hours, got %d", n)
	}
}

func TestAnswer_BoundsTheHoursAndDefaults(t *testing.T) {
	count := func(h int) int {
		got, _ := answer(t.Context(), fake{res: weather.Result{Forecast: forecast()}}, now, args{Hours: h})
		return strings.Count(got, "\"condition\": \"showers\"")
	}
	if count(0) != defaultHours || count(-5) != defaultHours || count(500) != maxHours {
		t.Errorf("hours: default %d, negative %d, huge %d", count(0), count(-5), count(500))
	}
}

// "Not set up" and "unavailable" are told apart, in fixed words; a service's own error text never reaches the model.
func TestAnswer_SaysWhyThereIsNoForecast(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{weather.ErrNotSetUp, "not set up"},
		{weather.ErrNoKey, "needs a key"},
		{weather.ErrCredential, "refused the key"},
		{errors.New("GET https://x/?key=SECRET: no such host"), "could not be read"},
	} {
		got, err := answer(t.Context(), fake{err: tc.err}, now, args{})
		if err != nil || !strings.Contains(got, tc.want) || strings.Contains(got, "SECRET") {
			t.Errorf("%v: %q, %v", tc.err, got, err)
		}
	}
}

func TestAnswer_SaysWhenItIsTheLastGoodReading(t *testing.T) {
	got, _ := answer(t.Context(), fake{res: weather.Result{Forecast: forecast(), Stale: true, Age: 95 * time.Minute}}, now, args{})
	if !strings.Contains(got, "95 minutes old") {
		t.Errorf("a stale reading must say so:\n%s", got)
	}
}

// The answer's keys are the shared contract with a dashboard panel's weather read (ADR-0118): a path the model tried here reads the same value there.
func TestAnswer_KeysAreTheSharedContractWithAPanelRead(t *testing.T) {
	f := forecast()
	f.Hours[0].PrecipitationProbability, f.Hours[0].Wind, f.Hours[0].FeelsLike = temp(10), temp(5), temp(3)
	f.Days[0].PrecipitationProbability, f.Days[0].Sunrise, f.Days[0].Sunset = temp(20), &now, &now
	got, err := answer(t.Context(), fake{res: weather.Result{Forecast: f}}, now, args{Hours: 1})
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Hours []map[string]any `json:"hours"`
		Days  []map[string]any `json:"days"`
	}
	if err := json.Unmarshal([]byte(got[strings.Index(got, "\n")+1:]), &body); err != nil {
		t.Fatal(err)
	}
	keysOf := func(m map[string]any) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	if want := slices.Sorted(slices.Values(stacksdk.WeatherAnswerHourKeys)); !slices.Equal(keysOf(body.Hours[0]), want) {
		t.Errorf("hour keys %v, want %v", keysOf(body.Hours[0]), want)
	}
	if want := slices.Sorted(slices.Values(stacksdk.WeatherAnswerDayKeys)); !slices.Equal(keysOf(body.Days[0]), want) {
		t.Errorf("day keys %v, want %v", keysOf(body.Days[0]), want)
	}
}
