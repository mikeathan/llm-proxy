package weather

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

// Night is each service's own word for "dark at that hour": Open-Meteo's is_day, WeatherAPI's is_day and the Met Office's night codes (0 clear night, 2
// partly cloudy night). An hour whose service gave no word is not night, so the art stays the day art rather than guess.
func nightFlags(hours []Hour) []bool {
	out := make([]bool, len(hours))
	for i, h := range hours {
		out[i] = h.Night
	}
	return out
}

func sameFlags(got, want []bool) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestOpenMeteoMarksTheHoursItSaysAreNotDaylight(t *testing.T) {
	body := `{"utc_offset_seconds":0,"timezone":"Europe/London",
"hourly":{"time":[1795932000,1795935600,1795939200],"temperature_2m":[9,9,9],"weather_code":[0,0,0],"precipitation_probability":[0,0,0],"wind_speed_10m":[1,1,1],"is_day":[0,1,null]},
"daily":{"time":[1795910400],"temperature_2m_max":[14],"temperature_2m_min":[8],"weather_code":[0],"precipitation_probability_max":[0],"sunrise":[1795937520],"sunset":[1795968060]}}`
	var seen url.URL
	om := serve(t, 200, body, &seen)
	f, err := om.Forecast(context.Background(), Place{Name: "London", Latitude: 51.5, Longitude: -0.1})
	if err != nil {
		t.Fatal(err)
	}
	if got := nightFlags(f.Hours); !sameFlags(got, []bool{true, false, false}) {
		t.Errorf("night = %v, want [true false false] (is_day 0 is night; 1 and null are not)", got)
	}
	if !strings.Contains(seen.Query().Get("hourly"), "is_day") {
		t.Errorf("the request must ask for is_day: %s", seen.Query().Get("hourly"))
	}
}

func TestWeatherAPIMarksTheHoursItSaysAreNotDaylight(t *testing.T) {
	body := `{"location":{"tz_id":"Europe/London"},"forecast":{"forecastday":[
 {"date":"2026-10-28","day":{"condition":{"code":1000}},"astro":{"sunrise":"07:05 AM","sunset":"04:51 PM"},
  "hour":[{"time_epoch":1793188800,"is_day":0,"condition":{"code":1000}},
          {"time_epoch":1793192400,"is_day":1,"condition":{"code":1000}},
          {"time_epoch":1793196000,"condition":{"code":1000}}]}]}}`
	rec := newRecorder(t, map[string]string{"/v1/forecast.json": body}, nil)
	f, err := (&WeatherAPI{Opener: rec.opener(), Key: "k", BaseURL: rec.srv.URL}).Forecast(context.Background(), bristol)
	if err != nil {
		t.Fatal(err)
	}
	if got := nightFlags(f.Hours); !sameFlags(got, []bool{true, false, false}) {
		t.Errorf("night = %v, want [true false false] (is_day 0 is night; 1 and a missing field are not)", got)
	}
}

func TestMetOfficeMarksItsNightCodes(t *testing.T) {
	hourly := `{"features":[{"properties":{"timeSeries":[
 {"time":"2026-10-28T00:00Z","significantWeatherCode":0},
 {"time":"2026-10-28T01:00Z","significantWeatherCode":2},
 {"time":"2026-10-28T12:00Z","significantWeatherCode":1},
 {"time":"2026-10-28T13:00Z","significantWeatherCode":3},
 {"time":"2026-10-28T14:00Z","significantWeatherCode":12}]}}]}`
	rec := newRecorder(t, map[string]string{"/sitespecific/v0/point/hourly": hourly, "/sitespecific/v0/point/daily": metOfficeDaily}, nil)
	f, err := (&MetOffice{Opener: rec.opener(), Key: "k", BaseURL: rec.srv.URL}).Forecast(context.Background(), bristol)
	if err != nil {
		t.Fatal(err)
	}
	if got := nightFlags(f.Hours); !sameFlags(got, []bool{true, true, false, false, false}) {
		t.Errorf("night = %v, want codes 0 and 2 only", got)
	}
	if f.Hours[0].Condition != ConditionClear || f.Hours[1].Condition != ConditionPartlyCloudy {
		t.Errorf("the night codes keep their conditions: %+v", f.Hours[:2])
	}
}
