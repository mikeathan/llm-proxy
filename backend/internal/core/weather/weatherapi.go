package weather

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// WeatherAPIAttribution is what the brief prints under WeatherAPI.com's weather, as the service asks.
const (
	weatherAPIHost        = "https://api.weatherapi.com"
	WeatherAPIAttribution = "Weather data by WeatherAPI.com."
)

// WeatherAPI reads forecasts from WeatherAPI.com. The key goes in the address (the service takes it nowhere else), so it travels as Request.Secret and is
// removed from every message. BaseURL is set only by tests.
type WeatherAPI struct {
	Opener  Opener
	Key     string
	BaseURL string
}

// weatherAPIConditions maps WeatherAPI's condition codes (weatherapi.com/docs/weather_conditions.json) onto the shared vocabulary. Haze, dust, smoke and
// smog have no shared word and stay unknown. 1063 ("patchy rain possible") is showers, as in the Nodeherder definition this table was checked against.
var weatherAPIConditions = map[int]Condition{
	1000: ConditionClear, 1003: ConditionPartlyCloudy, 1006: ConditionCloudy, 1009: ConditionCloudy,
	1030: ConditionFog, 1063: ConditionShowers, 1066: ConditionSnow, 1069: ConditionSnow,
	1072: ConditionDrizzle, 1087: ConditionThunderstorm, 1114: ConditionSnow, 1117: ConditionSnow,
	1135: ConditionFog, 1147: ConditionFog, 1150: ConditionDrizzle, 1153: ConditionDrizzle,
	1168: ConditionDrizzle, 1171: ConditionDrizzle, 1180: ConditionRain, 1183: ConditionRain,
	1186: ConditionRain, 1189: ConditionRain, 1192: ConditionRain, 1195: ConditionRain,
	1198: ConditionRain, 1201: ConditionRain, 1204: ConditionSnow, 1207: ConditionSnow,
	1210: ConditionSnow, 1213: ConditionSnow, 1216: ConditionSnow, 1219: ConditionSnow,
	1222: ConditionSnow, 1225: ConditionSnow, 1237: ConditionSnow, 1240: ConditionShowers,
	1243: ConditionShowers, 1246: ConditionShowers, 1249: ConditionSnow, 1252: ConditionSnow,
	1255: ConditionSnow, 1258: ConditionSnow, 1261: ConditionSnow, 1264: ConditionSnow,
	1273: ConditionThunderstorm, 1276: ConditionThunderstorm, 1279: ConditionThunderstorm, 1282: ConditionThunderstorm,
}

type weatherAPIAnswer struct {
	Location struct {
		TZID string `json:"tz_id"`
	} `json:"location"`
	Forecast struct {
		Days []struct {
			Date string `json:"date"`
			Day  struct {
				Max       *float64 `json:"maxtemp_c"`
				Min       *float64 `json:"mintemp_c"`
				Rain      *float64 `json:"daily_chance_of_rain"`
				Snow      *float64 `json:"daily_chance_of_snow"`
				Condition struct {
					Code int `json:"code"`
				} `json:"condition"`
			} `json:"day"`
			Astro struct {
				Sunrise string `json:"sunrise"`
				Sunset  string `json:"sunset"`
			} `json:"astro"`
			Hours []struct {
				Epoch     int64    `json:"time_epoch"`
				Temp      *float64 `json:"temp_c"`
				FeelsLike *float64 `json:"feelslike_c"`
				Wind      *float64 `json:"wind_kph"`
				IsDay     *float64 `json:"is_day"`
				Rain      *float64 `json:"chance_of_rain"`
				Condition struct {
					Code int `json:"code"`
				} `json:"condition"`
			} `json:"hour"`
		} `json:"forecastday"`
	} `json:"forecast"`
}

func (w *WeatherAPI) base() string {
	if w.BaseURL != "" {
		return w.BaseURL
	}
	return weatherAPIHost
}

// Forecast reads the coming days for the place; a free account is given the first three of them. Only its rounded coordinates are sent, with the key.
func (w *WeatherAPI) Forecast(ctx context.Context, p Place) (Forecast, error) {
	if !p.Valid() {
		return Forecast{}, ErrInvalidPlace
	}
	if strings.TrimSpace(w.Key) == "" {
		return Forecast{}, fmt.Errorf("%w: no key is set", ErrCredential)
	}
	r := p.Rounded()
	q := url.Values{}
	q.Set("q", strconv.FormatFloat(r.Latitude, 'f', 1, 64)+","+strconv.FormatFloat(r.Longitude, 'f', 1, 64))
	q.Set("days", strconv.Itoa(forecastDays))
	q.Set("aqi", "no")
	q.Set("alerts", "no")
	var raw weatherAPIAnswer
	req := Request{URL: w.base() + "/v1/forecast.json?" + q.Encode(), Header: map[string]string{"Accept": "application/json"}, Secret: url.Values{"key": {strings.TrimSpace(w.Key)}}}
	if err := fetchJSON(ctx, w.Opener, req, &raw); err != nil {
		return Forecast{}, err
	}
	return buildWeatherAPI(r, raw)
}

func buildWeatherAPI(p Place, raw weatherAPIAnswer) (Forecast, error) {
	loc, err := time.LoadLocation(raw.Location.TZID)
	if err != nil || raw.Location.TZID == "" {
		return Forecast{}, fmt.Errorf("%w: the answer names no known time zone", ErrUnavailable)
	}
	if len(raw.Forecast.Days) == 0 {
		return Forecast{}, fmt.Errorf("%w: the answer has no days", ErrUnavailable)
	}
	f := Forecast{Place: p, Timezone: raw.Location.TZID, FetchedAt: time.Now().UTC(), Attribution: WeatherAPIAttribution}
	for _, d := range raw.Forecast.Days[:min(len(raw.Forecast.Days), maxDays)] {
		for _, h := range d.Hours {
			if len(f.Hours) == maxHours {
				break
			}
			f.Hours = append(f.Hours, Hour{
				Time: time.Unix(h.Epoch, 0).UTC(), Condition: weatherAPICondition(h.Condition.Code),
				Temperature: within(h.Temp, minTemperature, maxTemperature), FeelsLike: within(h.FeelsLike, minTemperature, maxTemperature),
				PrecipitationProbability: within(h.Rain, 0, 100), Wind: within(h.Wind, 0, maxWind), Night: isNight(h.IsDay),
			})
		}
		if _, err := time.Parse("2006-01-02", d.Date); err != nil {
			continue
		}
		f.Days = append(f.Days, Day{
			Date: d.Date, Condition: weatherAPICondition(d.Day.Condition.Code),
			High: within(d.Day.Max, minTemperature, maxTemperature), Low: within(d.Day.Min, minTemperature, maxTemperature),
			PrecipitationProbability: within(higher(d.Day.Rain, d.Day.Snow), 0, 100), Sunrise: clock(d.Date, d.Astro.Sunrise, loc), Sunset: clock(d.Date, d.Astro.Sunset, loc),
		})
	}
	if len(f.Hours) == 0 {
		return Forecast{}, fmt.Errorf("%w: the answer has no usable hours", ErrUnavailable)
	}
	return f, nil
}

func weatherAPICondition(code int) Condition {
	if c, ok := weatherAPIConditions[code]; ok {
		return c
	}
	return ConditionUnknown
}

// higher is the larger of two probabilities that are known; unknown when neither is.
func higher(a, b *float64) *float64 {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case *b > *a:
		return b
	}
	return a
}

// clock reads a local time such as "06:12 AM" on a date in the place's zone; "No sunrise" and anything else unreadable is unknown.
func clock(date, text string, loc *time.Location) *time.Time {
	t, err := time.ParseInLocation("2006-01-02 03:04 PM", date+" "+strings.TrimSpace(text), loc)
	if err != nil {
		return nil
	}
	u := t.UTC()
	return &u
}
