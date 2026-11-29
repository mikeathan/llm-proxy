package brief

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

func hours(n int) []stacksdk.WeatherHour {
	out := make([]stacksdk.WeatherHour, n)
	for i := range out {
		out[i] = stacksdk.WeatherHour{Time: "2026-11-21T07:00:00Z", Condition: "rain", HasTemperature: true, Temperature: 8}
	}
	return out
}

// The weather block is stored only when the edition asks, is bounded, and the model never sees it.
func TestPublisher_WeatherBlockIsStoredAndNeverShownToTheModel(t *testing.T) {
	r, p, m := publishRig(t, func(e *Edition) { e.Weather = true })
	p.Weather = func(_ context.Context, n int) (stacksdk.WeatherView, error) {
		if n != WeatherHours {
			t.Errorf("asked for %d hours", n)
		}
		return stacksdk.WeatherView{Place: "SECRET-PLACE", Hours: hours(WeatherHours + 3)}, nil
	}
	r.at(6, 45)
	is, err := p.MakeNow(context.Background(), r.store.Editions()[0].ID, nil)
	if err != nil || is.Weather == nil || is.Weather.View == nil || len(is.Weather.View.Hours) != WeatherHours || is.Weather.Unavailable || is.Weather.NotSetUp {
		t.Fatalf("weather block: %+v, %v", is.Weather, err)
	}
	if len(m.prompts) == 0 {
		t.Fatal("the model was never asked, so this proves nothing")
	}
	for _, prompt := range m.prompts {
		if strings.Contains(prompt, "SECRET-PLACE") {
			t.Errorf("the model saw the place: %q", prompt)
		}
	}
	r2, p2, _ := publishRig(t, nil)
	p2.Weather = func(context.Context, int) (stacksdk.WeatherView, error) {
		return stacksdk.WeatherView{Hours: hours(1)}, nil
	}
	r2.at(6, 45)
	if is, _ := p2.MakeNow(context.Background(), r2.store.Editions()[0].ID, nil); is.Weather != nil {
		t.Errorf("an edition that did not ask has no block: %+v", is.Weather)
	}
}

// Not set up, unreadable and an empty forecast are three different answers, and none of them is fine weather.
func TestWeatherBlock_SaysWhyThereIsNoForecast(t *testing.T) {
	cases := []struct {
		name         string
		view         stacksdk.WeatherView
		err          error
		notSet, down bool
	}{
		{"not set up", stacksdk.WeatherView{}, stacksdk.Errorf(stacksdk.CodeUnavailable, stacksdk.WeatherNotSetUp), true, false},
		{"unreadable", stacksdk.WeatherView{}, stacksdk.Errorf(stacksdk.CodeUnavailable, "weather could not be read"), false, true},
		{"plain error", stacksdk.WeatherView{}, errors.New("boom"), false, true},
		{"no hours", stacksdk.WeatherView{Place: "x"}, nil, false, true},
	}
	for _, c := range cases {
		b := weatherBlock(context.Background(), func(context.Context, int) (stacksdk.WeatherView, error) { return c.view, c.err })
		if b.NotSetUp != c.notSet || b.Unavailable != c.down || b.View != nil {
			t.Errorf("%s: %+v", c.name, b)
		}
	}
}

func TestEdition_WeatherAloneIsEnough(t *testing.T) {
	if _, err := (Edition{Name: "W", ReadyBy: "07:00", Weather: true}).Normalize(func(int64) bool { return false }); err != nil {
		t.Errorf("a weather-only edition: %v", err)
	}
}
