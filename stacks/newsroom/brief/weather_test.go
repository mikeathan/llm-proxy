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

func forecast(_ context.Context, n int) (stacksdk.WeatherView, error) {
	return stacksdk.WeatherView{Place: "SECRET-PLACE", Hours: hours(n + 3)}, nil
}

func makeIssue(t *testing.T, edit func(*Edition), read func(context.Context, int) (stacksdk.WeatherView, error)) (Issue, *fakeModel) {
	t.Helper()
	r, p, m := publishRig(t, edit)
	p.Weather = read
	r.at(6, 45)
	is, err := p.MakeNow(context.Background(), r.store.Editions()[0].ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	return is, m
}

// An edition that says nothing about weather gets the block (it is on by default, so a brief made before it existed shows it too); the block is bounded and
// the model never sees it.
func TestPublisher_WeatherIsOnByDefaultBoundedAndNeverShownToTheModel(t *testing.T) {
	is, m := makeIssue(t, nil, func(_ context.Context, n int) (stacksdk.WeatherView, error) {
		if n != WeatherHours {
			t.Errorf("asked for %d hours", n)
		}
		return forecast(nil, n)
	})
	if is.Weather == nil || is.Weather.View == nil || len(is.Weather.View.Hours) != WeatherHours || is.Weather.Unavailable {
		t.Fatalf("weather block: %+v", is.Weather)
	}
	if len(m.prompts) == 0 {
		t.Fatal("the model was never asked, so this proves nothing")
	}
	for _, prompt := range m.prompts {
		if strings.Contains(prompt, "SECRET-PLACE") {
			t.Errorf("the model saw the place: %q", prompt)
		}
	}
}

func TestPublisher_AnEditionThatTurnedWeatherOffHasNoBlock(t *testing.T) {
	is, _ := makeIssue(t, func(e *Edition) { e.NoWeather = true }, forecast)
	if is.Weather != nil {
		t.Errorf("opted out, yet: %+v", is.Weather)
	}
}

// Weather that is not set up is the owner's choice, not a fault: the brief says nothing. Set up but unreadable is said, gently, and is never fine weather.
func TestWeatherBlock_NotSetUpIsNothingAndUnreadableIsSaid(t *testing.T) {
	cases := []struct {
		name string
		view stacksdk.WeatherView
		err  error
		none bool
	}{
		{"not set up", stacksdk.WeatherView{}, stacksdk.Errorf(stacksdk.CodeUnavailable, stacksdk.WeatherNotSetUp), true},
		{"unreadable", stacksdk.WeatherView{}, stacksdk.Errorf(stacksdk.CodeUnavailable, "weather could not be read"), false},
		{"plain error", stacksdk.WeatherView{}, errors.New("boom"), false},
		{"no hours", stacksdk.WeatherView{Place: "x"}, nil, false},
	}
	for _, c := range cases {
		b := weatherBlock(context.Background(), func(context.Context, int) (stacksdk.WeatherView, error) { return c.view, c.err })
		switch {
		case c.none && b != nil:
			t.Errorf("%s: want no block, got %+v", c.name, b)
		case !c.none && (b == nil || !b.Unavailable || b.View != nil):
			t.Errorf("%s: want an unavailable block, got %+v", c.name, b)
		}
	}
}

// Weather is on in every edition, so it cannot make an edition valid without a section.
func TestEdition_WeatherDoesNotStandInForASection(t *testing.T) {
	if _, err := (Edition{Name: "W", ReadyBy: "07:00"}).Normalize(func(int64) bool { return false }); err == nil {
		t.Error("an edition with no section and no other block must be refused")
	}
}

// The phone summary carries the first coming hour as typed values and never the place; not set up, unreadable and a last-good forecast give no weather.
func TestSummary_CarriesTheFirstHourAndNeverThePlace(t *testing.T) {
	view := stacksdk.WeatherView{Place: "SECRET-PLACE", Attribution: "x", Hours: []stacksdk.WeatherHour{
		{Time: "2026-11-21T07:00:00Z", Condition: "rain", HasTemperature: true, Temperature: 8, HasRainChance: true, RainChance: 70},
		{Time: "2026-11-21T08:00:00Z", Condition: "clear"},
	}}
	got := Summary(Issue{Name: "Morning", Weather: &WeatherBlock{View: &view}}).Weather
	if got.Condition != "rain" || !got.HasTemperature || got.Temperature != 8 || got.RainChance != 70 {
		t.Errorf("weather = %+v", got)
	}
	for name, b := range map[string]*WeatherBlock{
		"not set up": nil, "unavailable": {Unavailable: true}, "no hours": {View: &stacksdk.WeatherView{}},
		"last good": {View: &stacksdk.WeatherView{Stale: true, Hours: view.Hours}},
	} {
		if got := Summary(Issue{Name: "Morning", Weather: b}).Weather; got != (stacksdk.BriefNoticeWeather{}) {
			t.Errorf("%s must send no weather: %+v", name, got)
		}
	}
}
