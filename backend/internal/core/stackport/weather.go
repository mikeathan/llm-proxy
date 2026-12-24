package stackport

import (
	"context"
	"errors"
	"time"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/weather"
)

// The fixed sentences a stack is told when it cannot be given the weather. Nothing from the service's answer or error crosses.
const msgWeatherUnavailable = "weather could not be read"

// WeatherSource is what the port reads: *weather.Service.
type WeatherSource interface {
	Forecast(ctx context.Context, fresh bool) (weather.Result, error)
}

// Weather is the SDK's Weather port over the core's one weather service (ADR-0092): the next hours for the owner's saved place, as a condition word, a
// temperature, a chance of rain and a wind speed. It holds no key, address or coordinates for the stack and reads the service's own cache. Nothing here
// writes, sends or fetches for the stack.
type Weather struct {
	Source WeatherSource
	Now    func() time.Time
}

// NextHours returns up to n hours (at least one, at most stacksdk.MaxWeatherHours) that begin after the current hour. Nothing set up is CodeUnavailable with
// stacksdk.WeatherNotSetUp; a service that cannot be read, or a forecast that has run out, is CodeUnavailable with a fixed sentence, never an empty list.
func (w Weather) NextHours(ctx context.Context, n int) (stacksdk.WeatherView, error) {
	n = max(1, min(n, stacksdk.MaxWeatherHours))
	res, err := w.Source.Forecast(ctx, false)
	switch {
	case errors.Is(err, weather.ErrNotSetUp), errors.Is(err, weather.ErrNoKey):
		return stacksdk.WeatherView{}, stacksdk.Errorf(stacksdk.CodeUnavailable, stacksdk.WeatherNotSetUp)
	case err != nil:
		return stacksdk.WeatherView{}, stacksdk.Errorf(stacksdk.CodeUnavailable, msgWeatherUnavailable)
	}
	now := time.Now
	if w.Now != nil {
		now = w.Now
	}
	at := now()
	hours := res.Forecast.NextHours(at, n)
	if len(hours) == 0 {
		return stacksdk.WeatherView{}, stacksdk.Errorf(stacksdk.CodeUnavailable, msgWeatherUnavailable)
	}
	return stacksdk.WeatherView{
		Place: res.Forecast.Place.Name, Attribution: res.Forecast.Attribution, Stale: res.Stale, AgeMinutes: int(res.Age / time.Minute),
		Hours: hourViews(hours), Days: dayViews(res.Forecast.DaysFrom(at)),
	}, nil
}

// hourViews are the hours as plain values; a value the service did not give is flagged unknown, never zero.
func hourViews(hours []weather.Hour) []stacksdk.WeatherHour {
	var out []stacksdk.WeatherHour
	for _, h := range hours {
		wh := stacksdk.WeatherHour{Time: h.Time.UTC().Format(time.RFC3339), Condition: string(h.Condition)}
		if h.Temperature != nil {
			wh.HasTemperature, wh.Temperature = true, *h.Temperature
		}
		if h.FeelsLike != nil {
			wh.HasFeelsLike, wh.FeelsLike = true, *h.FeelsLike
		}
		if h.PrecipitationProbability != nil {
			wh.HasRainChance, wh.RainChance = true, *h.PrecipitationProbability
		}
		if h.Wind != nil {
			wh.HasWind, wh.WindKmh = true, *h.Wind
		}
		wh.Night = h.Night
		out = append(out, wh)
	}
	return out
}

// dayViews are the first stacksdk.MaxWeatherDays days as plain values, with unknowns flagged.
func dayViews(days []weather.Day) []stacksdk.WeatherDay {
	var out []stacksdk.WeatherDay
	for _, d := range days {
		if len(out) == stacksdk.MaxWeatherDays {
			break
		}
		wd := stacksdk.WeatherDay{Date: d.Date, Condition: string(d.Condition)}
		if d.High != nil {
			wd.HasHigh, wd.High = true, *d.High
		}
		if d.Low != nil {
			wd.HasLow, wd.Low = true, *d.Low
		}
		if d.PrecipitationProbability != nil {
			wd.HasRainChance, wd.RainChance = true, *d.PrecipitationProbability
		}
		wd.Sunrise, wd.Sunset = instantText(d.Sunrise), instantText(d.Sunset)
		out = append(out, wd)
	}
	return out
}

// instantText is a moment as RFC 3339 in UTC, or empty when it is not known.
func instantText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
