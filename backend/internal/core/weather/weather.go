// Package weather reads a forecast for one place and hands the Newsroom brief the next few hours. It knows nothing of the brief: a provider turns a
// forecast service's answer into the plain values below, and a value the service did not give stays unknown (a nil pointer), never a measured zero.
//
// The network client is injected by the caller, so every call passes the same guardrails as any other outbound request (CONSTITUTION I.2); this
// package never builds a client of its own.
package weather

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"
)

// Condition is the provider-independent weather vocabulary the brief's line art is drawn from.
type Condition string

// The conditions a provider maps its own codes onto; a code it does not know is ConditionUnknown.
const (
	ConditionUnknown      Condition = "unknown"
	ConditionClear        Condition = "clear"
	ConditionPartlyCloudy Condition = "partly_cloudy"
	ConditionCloudy       Condition = "cloudy"
	ConditionFog          Condition = "fog"
	ConditionDrizzle      Condition = "drizzle"
	ConditionRain         Condition = "rain"
	ConditionShowers      Condition = "showers"
	ConditionSnow         Condition = "snow"
	ConditionThunderstorm Condition = "thunderstorm"
)

// ErrUnavailable wraps every failure to get a usable forecast (no network, a refusal, a rate limit, an answer that cannot be read). The brief shows
// "weather unavailable" and carries on; it never falls back to another kind of lookup.
var ErrUnavailable = errors.New("weather unavailable")

// ErrCredential is a forecast service refusing the key (or the account's quota): waiting does not help, the owner has to act. It is also ErrUnavailable,
// so a reader that only needs "no weather now" handles both with one check.
var ErrCredential = fmt.Errorf("%w: the service refused the key", ErrUnavailable)

// ErrInvalidPlace is a place outside the world's coordinates; nothing is sent for it.
var ErrInvalidPlace = errors.New("invalid place")

// Place is where the weather is for. Only the coordinates, rounded to a tenth of a degree (about 10 km), are ever sent to a provider; Name is for
// the screen.
type Place struct {
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Rounded returns the place with its coordinates rounded to a tenth of a degree.
func (p Place) Rounded() Place {
	p.Latitude = math.Round(p.Latitude*10) / 10
	p.Longitude = math.Round(p.Longitude*10) / 10
	return p
}

// Valid reports whether the coordinates are a point on Earth. The origin (0, 0) is the unset value and is refused, so a missing setting is never
// sent as the Gulf of Guinea.
func (p Place) Valid() bool {
	return (p.Latitude != 0 || p.Longitude != 0) && math.Abs(p.Latitude) <= 90 && math.Abs(p.Longitude) <= 180
}

// Hour is the forecast for one hour. A nil value is unknown.
type Hour struct {
	Time                     time.Time `json:"time"`
	Condition                Condition `json:"condition"`
	Temperature              *float64  `json:"temperature,omitempty"`
	FeelsLike                *float64  `json:"feels_like,omitempty"`
	PrecipitationProbability *float64  `json:"precipitation_probability,omitempty"`
	Wind                     *float64  `json:"wind,omitempty"`
	// Night is true when the service says the hour is dark (its own is_day or night code). An hour with no such word is not night: the art stays the day art.
	Night bool `json:"night,omitempty"`
}

// Day is the forecast for one calendar day at the place. A nil value is unknown.
type Day struct {
	Date                     string     `json:"date"`
	Condition                Condition  `json:"condition"`
	High                     *float64   `json:"high,omitempty"`
	Low                      *float64   `json:"low,omitempty"`
	PrecipitationProbability *float64   `json:"precipitation_probability,omitempty"`
	Sunrise                  *time.Time `json:"sunrise,omitempty"`
	Sunset                   *time.Time `json:"sunset,omitempty"`
}

// Forecast is what the brief keeps: a short, bounded horizon. Temperatures are in °C, wind in km/h, probabilities in percent.
type Forecast struct {
	Place       Place     `json:"place"`
	Timezone    string    `json:"timezone"`
	FetchedAt   time.Time `json:"fetched_at"`
	Hours       []Hour    `json:"hours"`
	Days        []Day     `json:"days"`
	Attribution string    `json:"attribution"`
}

// NextHours returns up to n hours that begin after from's own hour: at 07:20 the first is 08:00. A forecast that has run out returns none.
func (f Forecast) NextHours(from time.Time, n int) []Hour {
	start := from.Truncate(time.Hour).Add(time.Hour)
	var out []Hour
	for _, h := range f.Hours {
		if len(out) == n {
			break
		}
		if !h.Time.Before(start) {
			out = append(out, h)
		}
	}
	return out
}

// DaysFrom returns the days from now's own day at the place on. A service may start its list with a day that has passed (the Met Office gives yesterday).
func (f Forecast) DaysFrom(now time.Time) []Day {
	loc, err := time.LoadLocation(f.Timezone)
	if err != nil {
		loc = time.UTC
	}
	today := now.In(loc).Format(time.DateOnly)
	var out []Day
	for _, d := range f.Days {
		if d.Date >= today {
			out = append(out, d)
		}
	}
	return out
}

// Geocoder finds places by name or postcode. It is separate from the forecast service on purpose: one geocoder (Open-Meteo's) serves every forecast
// provider, because some (the Met Office) have none, and the owner is told which host receives what they type.
type Geocoder interface {
	Search(ctx context.Context, text string) ([]Place, error)
}

// Forecaster reads a forecast for one place. Each weather service is one implementation and one row of the table in registry.go.
type Forecaster interface {
	Forecast(ctx context.Context, p Place) (Forecast, error)
}
