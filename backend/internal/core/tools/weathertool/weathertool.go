// Package weathertool gives the assistant the weather tool: the saved place's next hours and days, read from the one weather service (ADR-0092) and
// shaped by weather.Read, the same function the dashboard card uses, so the two cannot disagree about "not set up", "unavailable" or how fresh a
// reading is.
//
// Nothing a service wrote reaches the model: conditions come from a fixed vocabulary, the numbers are numbers, and a failure is a fixed sentence.
// The place's name and its coordinates are the owner's location and are left out; the model is told the reading is for the saved place.
package weathertool

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/internal/core/weather"
	"llm-proxy/models"
)

// Hours asked for when the model gives none, and the most it may ask for.
const (
	defaultHours = 6
	maxHours     = 24
)

// Reader is the weather service as the tool uses it: *weather.Service.
type Reader interface {
	Forecast(ctx context.Context, fresh bool) (weather.Result, error)
}

// Module builds the tool module.
func Module(r Reader, now func() time.Time) toolregistry.Module {
	return toolregistry.Module{
		Handlers: map[string]toolregistry.ToolHandler{
			models.ToolWeather: toolregistry.Handle(func(ctx context.Context, a args) (any, error) { return answer(ctx, r, now(), a) }),
		},
	}
}

type args struct {
	Hours int `json:"hours"`
}

// shown is the reading without the owner's place name.
type shown struct {
	Hours []weather.HourReading `json:"hours,omitempty"`
	Days  []weather.DayReading  `json:"days,omitempty"`
}

func answer(ctx context.Context, r Reader, now time.Time, a args) (string, error) {
	hours := a.Hours
	if hours <= 0 {
		hours = defaultHours
	}
	hours = min(hours, maxHours)
	res, err := r.Forecast(ctx, false)
	reading := weather.Read(res, err, now, hours)
	if reading.State != weather.StateOK {
		return reading.Problem, nil
	}
	body, err := json.MarshalIndent(shown{Hours: reading.Hours, Days: reading.Days}, "", " ")
	if err != nil {
		return "", fmt.Errorf("failed to encode the forecast: %w", err)
	}
	head := "weather: the owner's saved place, which is private: never look it up, guess it or put it in a request. Temperatures are °C, wind km/h, rain chance percent; a value that is missing was not given by the service."
	if reading.Stale {
		head += fmt.Sprintf(" This is the last reading that worked, %d minutes old: the service could not be reached just now, say so.", reading.AgeMinutes)
	}
	if reading.Attribution != "" {
		head += " Source: " + reading.Attribution + "."
	}
	return head + "\n" + string(body), nil
}
