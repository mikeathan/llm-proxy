package stackport

import (
	"context"
	"errors"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/weather"
)

type fakeSource struct {
	res weather.Result
	err error
}

func (f fakeSource) Forecast(context.Context, bool) (weather.Result, error) { return f.res, f.err }

func hoursFrom(start time.Time, n int) []weather.Hour {
	t := 11.0
	var out []weather.Hour
	for i := 0; i < n; i++ {
		out = append(out, weather.Hour{Time: start.Add(time.Duration(i) * time.Hour), Condition: weather.ConditionRain, Temperature: &t})
	}
	return out
}

func TestWeatherPortGivesTheNextHoursAsPlainValues(t *testing.T) {
	now := time.Date(2026, 11, 28, 7, 20, 0, 0, time.UTC)
	src := fakeSource{res: weather.Result{Forecast: weather.Forecast{Place: weather.Place{Name: "Bristol"}, Hours: hoursFrom(now.Truncate(time.Hour), 30), Attribution: "by X"}, Stale: true, Age: 95 * time.Minute}}
	got, err := Weather{Source: src, Now: func() time.Time { return now }}.NextHours(context.Background(), 4)
	if err != nil || got.Place != "Bristol" || len(got.Hours) != 4 || got.Hours[0].Time != "2026-11-28T08:00:00Z" || got.Hours[0].Condition != "rain" || !got.Hours[0].HasTemperature || got.Hours[0].Temperature != 11 || got.Hours[0].HasWind || got.Hours[0].HasRainChance || got.Attribution != "by X" || !got.Stale || got.AgeMinutes != 95 {
		t.Fatalf("%+v, %v", got, err)
	}
	if view, _ := (Weather{Source: src, Now: func() time.Time { return now }}).NextHours(context.Background(), 500); len(view.Hours) != stacksdk.MaxWeatherHours {
		t.Errorf("one answer is bounded: %d hours", len(view.Hours))
	}
	if view, _ := (Weather{Source: src, Now: func() time.Time { return now }}).NextHours(context.Background(), -3); len(view.Hours) != 1 {
		t.Errorf("at least one hour: %d", len(view.Hours))
	}
}

func TestWeatherPortSaysNotSetUpAndUnavailableInFixedWordsNeverAnEmptyList(t *testing.T) {
	now := time.Date(2026, 11, 28, 7, 20, 0, 0, time.UTC)
	cases := map[string]struct {
		src  fakeSource
		want string
	}{
		"nothing chosen":      {fakeSource{err: weather.ErrNotSetUp}, stacksdk.WeatherNotSetUp},
		"a key still to give": {fakeSource{err: weather.ErrNoKey}, stacksdk.WeatherNotSetUp},
		"a refused key":       {fakeSource{err: weather.ErrCredential}, msgWeatherUnavailable},
		"unreachable":         {fakeSource{err: errors.Join(weather.ErrUnavailable, errors.New("https://x?key=SECRET"))}, msgWeatherUnavailable},
		"run out":             {fakeSource{res: weather.Result{Forecast: weather.Forecast{Hours: hoursFrom(now.Add(-48*time.Hour), 3)}}}, msgWeatherUnavailable},
	}
	for name, c := range cases {
		_, err := Weather{Source: c.src, Now: func() time.Time { return now }}.NextHours(context.Background(), 3)
		var se *stacksdk.Error
		if !errors.As(err, &se) || se.Code != stacksdk.CodeUnavailable || se.Message != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The port carries the coming days too, bounded, and a high, low or chance the service did not give is not known rather than zero.
func TestWeatherPortGivesTheComingDaysBoundedWithUnknownsFlagged(t *testing.T) {
	now := time.Date(2026, 11, 28, 7, 20, 0, 0, time.UTC)
	high, zero := 10.5, 0.0
	var days []weather.Day
	for i := 0; i < 8; i++ {
		days = append(days, weather.Day{Date: "2026-11-28", Condition: weather.ConditionCloudy, High: &high, Low: &zero})
	}
	src := fakeSource{res: weather.Result{Forecast: weather.Forecast{Hours: hoursFrom(now.Truncate(time.Hour), 5), Days: days}}}
	got, err := Weather{Source: src, Now: func() time.Time { return now }}.NextHours(context.Background(), 2)
	if err != nil || len(got.Days) != stacksdk.MaxWeatherDays {
		t.Fatalf("%d days, %v", len(got.Days), err)
	}
	d := got.Days[0]
	if d.Date != "2026-11-28" || d.Condition != "cloudy" || !d.HasHigh || d.High != 10.5 || !d.HasLow || d.Low != 0 || d.HasRainChance {
		t.Errorf("%+v", d)
	}
}

func TestWeatherPortCarriesNightAndOnlyNight(t *testing.T) {
	now := time.Date(2026, 11, 28, 22, 20, 0, 0, time.UTC)
	hours := hoursFrom(now.Truncate(time.Hour), 4)
	hours[1].Night = true // the first hour after now
	src := fakeSource{res: weather.Result{Forecast: weather.Forecast{Place: weather.Place{Name: "Bristol"}, Hours: hours}}}
	got, err := Weather{Source: src, Now: func() time.Time { return now }}.NextHours(context.Background(), 3)
	if err != nil || len(got.Hours) != 3 || !got.Hours[0].Night || got.Hours[1].Night {
		t.Fatalf("night must cross the port hour by hour: %+v, %v", got.Hours, err)
	}
}
