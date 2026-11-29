package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"llm-proxy/internal/core/weather"
)

// WeatherControl is the weather service as the handlers use it: *weather.Service.
type WeatherControl interface {
	Search(ctx context.Context, text string) ([]weather.Place, error)
	Forecast(ctx context.Context, fresh bool) (weather.Result, error)
}

// testHours is how many hours the Settings test shows: enough to see it works, few enough to read at a glance.
const testHours = 6

// WeatherHandlers serve the two actions of Settings · Weather: finding a place, and testing the saved setup. The service and place are saved with the
// rest of the settings (PUT /admin/api/system, the weather block) and the key as a tool secret; neither is read back here.
type WeatherHandlers struct {
	weather WeatherControl
	now     func() time.Time
}

func NewWeatherHandlers(w WeatherControl) *WeatherHandlers {
	return &WeatherHandlers{weather: w, now: time.Now}
}

type weatherPlaceView struct {
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Search lists places for `?q=`. What is typed goes to Open-Meteo's geocoder only.
func (h *WeatherHandlers) Search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSONError(w, http.StatusBadRequest, "say a town or postcode")
		return
	}
	places, err := h.weather.Search(r.Context(), q)
	if err != nil {
		if errors.Is(err, weather.ErrInvalidPlace) {
			writeJSONError(w, http.StatusBadRequest, "say a town or postcode")
			return
		}
		writeJSONError(w, http.StatusBadGateway, "the place search could not be reached: "+err.Error())
		return
	}
	out := make([]weatherPlaceView, len(places))
	for i, p := range places {
		out[i] = weatherPlaceView{Name: p.Name, Latitude: p.Latitude, Longitude: p.Longitude}
	}
	respondJSON(w, map[string]any{"places": out})
}

type weatherHourView struct {
	Time        time.Time `json:"time"`
	Condition   string    `json:"condition"`
	Temperature *float64  `json:"temperature,omitempty"`
	RainChance  *float64  `json:"precipitation_probability,omitempty"`
	WindKmh     *float64  `json:"wind,omitempty"`
}

type weatherDayView struct {
	Date       string   `json:"date"`
	Condition  string   `json:"condition"`
	High       *float64 `json:"high,omitempty"`
	Low        *float64 `json:"low,omitempty"`
	RainChance *float64 `json:"precipitation_probability,omitempty"`
}

// Test reads the saved setup fresh (the cache is skipped) and answers with what the service would show: the next hours, the days, the attribution, and
// the problem in words when it cannot. It answers 200 either way, so the screen can show the cause beside the form.
func (h *WeatherHandlers) Test(w http.ResponseWriter, r *http.Request) {
	res, err := h.weather.Forecast(r.Context(), true)
	if err != nil {
		respondJSON(w, map[string]any{"ok": false, "state": weatherProblemState(err), "problem": weatherProblemWords(err)})
		return
	}
	f := res.Forecast
	hours := []weatherHourView{}
	for _, hr := range f.NextHours(h.now(), testHours) {
		hours = append(hours, weatherHourView{Time: hr.Time, Condition: string(hr.Condition), Temperature: hr.Temperature, RainChance: hr.PrecipitationProbability, WindKmh: hr.Wind})
	}
	days := []weatherDayView{}
	for _, d := range f.Days {
		days = append(days, weatherDayView{Date: d.Date, Condition: string(d.Condition), High: d.High, Low: d.Low, RainChance: d.PrecipitationProbability})
	}
	respondJSON(w, map[string]any{
		"ok": true, "place": f.Place.Name, "timezone": f.Timezone, "hours": hours, "days": days, "attribution": f.Attribution,
		"stale": res.Stale, "problem": res.Problem,
	})
}

func weatherProblemState(err error) string {
	switch {
	case errors.Is(err, weather.ErrNotSetUp):
		return "not_set_up"
	case errors.Is(err, weather.ErrNoKey):
		return "no_key"
	case errors.Is(err, weather.ErrCredential):
		return "key_refused"
	}
	return "unavailable"
}

func weatherProblemWords(err error) string {
	switch weatherProblemState(err) {
	case "not_set_up":
		return "Choose a place and a service, save, then test."
	case "no_key":
		return "This service needs a key. Paste it, save, then test."
	}
	return err.Error()
}
