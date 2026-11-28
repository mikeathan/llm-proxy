package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Open-Meteo's hosts: the forecast API and its geocoder. Both are keyless; the free hosted service is for non-commercial use.
const (
	openMeteoForecastURL = "https://api.open-meteo.com"
	openMeteoGeocodeURL  = "https://geocoding-api.open-meteo.com"
	// OpenMeteoAttribution is what the brief prints under the weather, as the service asks.
	OpenMeteoAttribution = "Weather data by Open-Meteo.com; places by GeoNames."
)

const (
	// maxResponseBytes bounds a decoded answer so a broken or hostile endpoint cannot stream unbounded data into memory.
	maxResponseBytes = 1 << 20
	// forecastDays is the horizon asked for: today and tomorrow cover the next hours of a morning or an evening edition.
	forecastDays = 2
	searchCount  = 8
	// maxHours and maxDays bound what is kept from an answer.
	maxHours = 24 * forecastDays
	maxDays  = forecastDays
)

// The physical limits a value must be inside to be believed; one outside is unknown, not clamped.
const (
	minTemperature = -90.0
	maxTemperature = 70.0
	maxWind        = 500.0
)

// OpenMeteo reads forecasts and places from Open-Meteo. Client must be the guarded client the caller hands every outbound request; the URLs default to
// the public hosts and are set only by tests.
type OpenMeteo struct {
	Client      *http.Client
	ForecastURL string
	GeocodeURL  string
}

// openMeteoConditions maps Open-Meteo's WMO weather codes onto the shared vocabulary.
var openMeteoConditions = map[int]Condition{
	0: ConditionClear, 1: ConditionPartlyCloudy, 2: ConditionPartlyCloudy, 3: ConditionCloudy,
	45: ConditionFog, 48: ConditionFog,
	51: ConditionDrizzle, 53: ConditionDrizzle, 55: ConditionDrizzle, 56: ConditionDrizzle, 57: ConditionDrizzle,
	61: ConditionRain, 63: ConditionRain, 65: ConditionRain, 66: ConditionRain, 67: ConditionRain,
	71: ConditionSnow, 73: ConditionSnow, 75: ConditionSnow, 77: ConditionSnow, 85: ConditionSnow, 86: ConditionSnow,
	80: ConditionShowers, 81: ConditionShowers, 82: ConditionShowers,
	95: ConditionThunderstorm, 96: ConditionThunderstorm, 97: ConditionThunderstorm, 99: ConditionThunderstorm,
}

func (o *OpenMeteo) forecastBase() string {
	if o.ForecastURL != "" {
		return o.ForecastURL
	}
	return openMeteoForecastURL
}

func (o *OpenMeteo) geocodeBase() string {
	if o.GeocodeURL != "" {
		return o.GeocodeURL
	}
	return openMeteoGeocodeURL
}

// get reads one bounded JSON answer. Any failure is ErrUnavailable; the status is in the words so a log says why, and the body never is.
func (o *OpenMeteo) get(ctx context.Context, endpoint string, into any) error {
	if o.Client == nil {
		return fmt.Errorf("%w: no network client", ErrUnavailable)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := o.Client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: the service answered HTTP %d", ErrUnavailable, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if len(body) > maxResponseBytes {
		return fmt.Errorf("%w: the answer was too large", ErrUnavailable)
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("%w: the answer could not be read", ErrUnavailable)
	}
	return nil
}

type openMeteoForecast struct {
	Timezone string `json:"timezone"`
	// UTCOffset is the place's offset from UTC in seconds. A daily time is local midnight written as if it were UTC, so the offset is added back to get
	// the date (hourly times, sunrise and sunset are real instants and need none).
	UTCOffset int64 `json:"utc_offset_seconds"`
	Hourly    struct {
		Time        []int64    `json:"time"`
		Temperature []*float64 `json:"temperature_2m"`
		Code        []*float64 `json:"weather_code"`
		Rain        []*float64 `json:"precipitation_probability"`
		Wind        []*float64 `json:"wind_speed_10m"`
	} `json:"hourly"`
	Daily struct {
		Time    []int64    `json:"time"`
		High    []*float64 `json:"temperature_2m_max"`
		Low     []*float64 `json:"temperature_2m_min"`
		Code    []*float64 `json:"weather_code"`
		Rain    []*float64 `json:"precipitation_probability_max"`
		Sunrise []*float64 `json:"sunrise"`
		Sunset  []*float64 `json:"sunset"`
	} `json:"daily"`
}

// Forecast reads the next hours and days for the place. Only the place's rounded coordinates are sent.
func (o *OpenMeteo) Forecast(ctx context.Context, p Place) (Forecast, error) {
	if !p.Valid() {
		return Forecast{}, ErrInvalidPlace
	}
	r := p.Rounded()
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(r.Latitude, 'f', 1, 64))
	q.Set("longitude", strconv.FormatFloat(r.Longitude, 'f', 1, 64))
	q.Set("timezone", "auto")
	q.Set("timeformat", "unixtime")
	q.Set("forecast_days", strconv.Itoa(forecastDays))
	q.Set("wind_speed_unit", "kmh")
	q.Set("temperature_unit", "celsius")
	q.Set("hourly", "temperature_2m,weather_code,precipitation_probability,wind_speed_10m")
	q.Set("daily", "temperature_2m_max,temperature_2m_min,weather_code,precipitation_probability_max,sunrise,sunset")
	var raw openMeteoForecast
	if err := o.get(ctx, o.forecastBase()+"/v1/forecast?"+q.Encode(), &raw); err != nil {
		return Forecast{}, err
	}
	return buildForecast(r, raw)
}

// buildForecast checks an answer's shape and turns it into the shared forecast. It refuses an answer whose columns do not line up with their times,
// because a misaligned column would put one hour's value on another.
func buildForecast(p Place, raw openMeteoForecast) (Forecast, error) {
	h, d := raw.Hourly, raw.Daily
	if len(h.Time) == 0 || len(h.Time) > maxHours*2 {
		return Forecast{}, fmt.Errorf("%w: the answer has no usable hours", ErrUnavailable)
	}
	if _, err := time.LoadLocation(raw.Timezone); err != nil || raw.Timezone == "" {
		return Forecast{}, fmt.Errorf("%w: the answer names no known time zone", ErrUnavailable)
	}
	if !aligned(len(h.Time), len(h.Temperature), len(h.Code), len(h.Rain), len(h.Wind)) || !aligned(len(d.Time), len(d.High), len(d.Low), len(d.Code), len(d.Rain), len(d.Sunrise), len(d.Sunset)) {
		return Forecast{}, fmt.Errorf("%w: the columns do not line up with their times", ErrUnavailable)
	}
	f := Forecast{Place: p, Timezone: raw.Timezone, FetchedAt: time.Now().UTC(), Attribution: OpenMeteoAttribution}
	for i, ts := range h.Time[:min(len(h.Time), maxHours)] {
		f.Hours = append(f.Hours, Hour{
			Time: time.Unix(ts, 0).UTC(), Condition: conditionAt(h.Code, i),
			Temperature: within(at(h.Temperature, i), minTemperature, maxTemperature), PrecipitationProbability: within(at(h.Rain, i), 0, 100), Wind: within(at(h.Wind, i), 0, maxWind),
		})
	}
	for i, ts := range d.Time[:min(len(d.Time), maxDays)] {
		f.Days = append(f.Days, Day{
			Date: time.Unix(ts+raw.UTCOffset, 0).UTC().Format("2006-01-02"), Condition: conditionAt(d.Code, i),
			High: within(at(d.High, i), minTemperature, maxTemperature), Low: within(at(d.Low, i), minTemperature, maxTemperature),
			PrecipitationProbability: within(at(d.Rain, i), 0, 100), Sunrise: instant(at(d.Sunrise, i)), Sunset: instant(at(d.Sunset, i)),
		})
	}
	return f, nil
}

// aligned reports whether every column that is present is as long as its times.
func aligned(times int, columns ...int) bool {
	for _, n := range columns {
		if n != 0 && n != times {
			return false
		}
	}
	return true
}

func at(col []*float64, i int) *float64 {
	if i >= len(col) {
		return nil
	}
	return col[i]
}

// within returns v when it is a believable value, else nil: a reading outside the physical range is unknown, never clamped or shown.
func within(v *float64, lo, hi float64) *float64 {
	if v == nil || *v < lo || *v > hi {
		return nil
	}
	return v
}

func instant(v *float64) *time.Time {
	if v == nil {
		return nil
	}
	t := time.Unix(int64(*v), 0).UTC()
	return &t
}

func conditionAt(col []*float64, i int) Condition {
	v := at(col, i)
	if v == nil {
		return ConditionUnknown
	}
	if c, ok := openMeteoConditions[int(*v)]; ok {
		return c
	}
	return ConditionUnknown
}

// Search lists places that match a name or postcode, with their rounded coordinates, so the owner picks one and no coordinates are typed.
func (o *OpenMeteo) Search(ctx context.Context, text string) ([]Place, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("%w: say a town or postcode", ErrInvalidPlace)
	}
	q := url.Values{}
	q.Set("name", text)
	q.Set("count", strconv.Itoa(searchCount))
	q.Set("language", "en")
	var raw struct {
		Results []struct {
			Name      string  `json:"name"`
			Admin1    string  `json:"admin1"`
			Country   string  `json:"country"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := o.get(ctx, o.geocodeBase()+"/v1/search?"+q.Encode(), &raw); err != nil {
		return nil, err
	}
	out := make([]Place, 0, len(raw.Results))
	for _, r := range raw.Results[:min(len(raw.Results), searchCount)] {
		p := Place{Name: placeLabel(r.Name, r.Admin1, r.Country), Latitude: r.Latitude, Longitude: r.Longitude}.Rounded()
		if p.Valid() {
			out = append(out, p)
		}
	}
	return out, nil
}

// placeLabel joins the name with its region and country, skipping what is empty or repeats the name.
func placeLabel(parts ...string) string {
	var kept []string
	for _, s := range parts {
		s = strings.TrimSpace(s)
		if s != "" && (len(kept) == 0 || s != kept[len(kept)-1]) {
			kept = append(kept, s)
		}
	}
	return strings.Join(kept, ", ")
}
