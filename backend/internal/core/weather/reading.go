package weather

import (
	"errors"
	"time"
)

// State is where a read of the weather stands, in the one vocabulary the card, the assistant's tool and the Settings test share. The states are kept
// apart on purpose: "not set up" means there is nothing to show (the brief makes no block for it), anything else means a forecast was expected and
// could not be had.
type State string

const (
	StateOK        State = "ok"
	StateNotSetUp  State = "not_set_up"
	StateNoKey     State = "no_key"
	StateKeyRefuse State = "key_refused"
	StateOffline   State = "unavailable"
)

// StateOf names what an error from Service.Forecast means; nil is StateOK.
func StateOf(err error) State {
	switch {
	case err == nil:
		return StateOK
	case errors.Is(err, ErrNotSetUp):
		return StateNotSetUp
	case errors.Is(err, ErrNoKey):
		return StateNoKey
	case errors.Is(err, ErrCredential):
		return StateKeyRefuse
	}
	return StateOffline
}

// Words is the fixed sentence for a state that has no forecast. It never carries the service's own text, so nothing a service said reaches a model or a
// card by this road; Settings is where each is fixed.
func (s State) Words() string {
	switch s {
	case StateNotSetUp:
		return "Weather is not set up. Choose a place and a service in Settings, Weather."
	case StateNoKey:
		return "The chosen weather service needs a key. Add it in Settings, Weather."
	case StateKeyRefuse:
		return "The weather service refused the key. Check it in Settings, Weather."
	case StateOffline:
		return "The weather could not be read just now."
	}
	return ""
}

// HourReading and DayReading are the values of Hour and Day a reader may show; a nil value is unknown, never zero.
type HourReading struct {
	Time       time.Time `json:"time"`
	Condition  Condition `json:"condition"`
	Temp       *float64  `json:"temperature,omitempty"`
	FeelsLike  *float64  `json:"feels_like,omitempty"`
	RainChance *float64  `json:"rain_chance,omitempty"`
	WindKmh    *float64  `json:"wind_kmh,omitempty"`
	Night      bool      `json:"night,omitempty"`
}

type DayReading struct {
	Date       string     `json:"date"`
	Condition  Condition  `json:"condition"`
	High       *float64   `json:"high,omitempty"`
	Low        *float64   `json:"low,omitempty"`
	RainChance *float64   `json:"rain_chance,omitempty"`
	Sunrise    *time.Time `json:"sunrise,omitempty"`
	Sunset     *time.Time `json:"sunset,omitempty"`
}

// Reading is the forecast as a reader outside the brief sees it: the next few hours and the coming days, with how fresh it is, or the state and its
// words when there is none. Place is the owner's own place name; a reader that sends text to a model leaves it out.
type Reading struct {
	State       State         `json:"state"`
	Problem     string        `json:"problem,omitempty"`
	Place       string        `json:"place,omitempty"`
	Hours       []HourReading `json:"hours,omitempty"`
	Days        []DayReading  `json:"days,omitempty"`
	Stale       bool          `json:"stale,omitempty"`
	AgeMinutes  int           `json:"age_minutes,omitempty"`
	Attribution string        `json:"attribution,omitempty"`
}

// MaxDays bounds the days a Reading carries: enough to plan a week, small enough for a card or a small model's window.
const MaxDays = 5

// Read turns the answer of Service.Forecast into a Reading of the next hours hours. This is the one place the three states, the staleness and the
// bounded horizon are decided, so the card and the assistant cannot drift apart.
func Read(res Result, err error, now time.Time, hours int) Reading {
	if state := StateOf(err); state != StateOK {
		return Reading{State: state, Problem: state.Words()}
	}
	f := res.Forecast
	out := Reading{State: StateOK, Place: f.Place.Name, Stale: res.Stale, Attribution: f.Attribution}
	if res.Stale {
		out.AgeMinutes = int(res.Age / time.Minute)
	}
	for _, h := range f.NextHours(now, hours) {
		out.Hours = append(out.Hours, HourReading{Time: h.Time, Condition: h.Condition, Temp: h.Temperature, FeelsLike: h.FeelsLike, RainChance: h.PrecipitationProbability, WindKmh: h.Wind, Night: h.Night})
	}
	for _, d := range f.DaysFrom(now) {
		if len(out.Days) == MaxDays {
			break
		}
		out.Days = append(out.Days, DayReading{Date: d.Date, Condition: d.Condition, High: d.High, Low: d.Low, RainChance: d.PrecipitationProbability, Sunrise: d.Sunrise, Sunset: d.Sunset})
	}
	return out
}
