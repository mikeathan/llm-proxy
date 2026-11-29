package models

import (
	"errors"
	"strings"
	"testing"
)

func TestWeatherConfigValidate(t *testing.T) {
	ok := &WeatherPlace{Name: "Bristol", Latitude: 51.5, Longitude: -2.6}
	for name, c := range map[string]WeatherConfig{
		"unset":           {},
		"a service only":  {Provider: WeatherProviderOpenMeteo},
		"a place and one": {Provider: WeatherProviderMetOffice, Place: ok},
		"the far corner":  {Provider: WeatherProviderWeatherAPI, Place: &WeatherPlace{Latitude: -90, Longitude: 180}},
	} {
		if err := c.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, c := range map[string]WeatherConfig{
		"unknown service":               {Provider: "accuweather"},
		"the origin is the unset value": {Provider: WeatherProviderOpenMeteo, Place: &WeatherPlace{Name: "x"}},
		"off the globe north":           {Place: &WeatherPlace{Latitude: 91, Longitude: 1}},
		"off the globe east":            {Place: &WeatherPlace{Latitude: 1, Longitude: 181}},
		"a very long name":              {Place: &WeatherPlace{Name: strings.Repeat("a", 121), Latitude: 1, Longitude: 1}},
	} {
		err := c.Validate()
		if !errors.Is(err, ErrInvalidWeather) || !IsWeatherConfigError(err) {
			t.Errorf("%s: want ErrInvalidWeather, got %v", name, err)
		}
	}
}

// What is stored is the place rounded to a tenth of a degree (about 10 km), never the exact point the owner picked.
func TestWeatherConfigNormalizedRoundsThePlaceAndLeavesTheOriginalAlone(t *testing.T) {
	in := WeatherConfig{Provider: WeatherProviderOpenMeteo, Place: &WeatherPlace{Name: "  Bristol ", Latitude: 51.4545, Longitude: -2.5879}}
	got := in.Normalized()
	if got.Place.Latitude != 51.5 || got.Place.Longitude != -2.6 || got.Place.Name != "Bristol" {
		t.Fatalf("normalized = %+v", got.Place)
	}
	if in.Place.Latitude != 51.4545 {
		t.Error("the caller's value must not change")
	}
	if (WeatherConfig{}).Normalized().Place != nil {
		t.Error("no place stays no place")
	}
}

func TestWeatherProviderIDsAreAllValid(t *testing.T) {
	for _, id := range WeatherProviderIDs() {
		if !id.Valid() {
			t.Errorf("%s", id)
		}
	}
	if !WeatherProvider("").Valid() || WeatherProvider("nope").Valid() {
		t.Error("empty means not chosen; anything else must be listed")
	}
}
