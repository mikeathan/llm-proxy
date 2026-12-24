package weather

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The Met Office DataHub site-specific service: hourly for the next two days, daily for the next week. UK only; the key goes in the apikey header.
const (
	metOfficeHost        = "https://data.hub.api.metoffice.gov.uk"
	MetOfficeAttribution = "Powered by Met Office data; places by Open-Meteo / GeoNames."
	// metOfficeZone: the service is for the United Kingdom, and its answers carry no zone of their own.
	metOfficeZone = "Europe/London"
	// metersPerSecondToKmh turns the service's wind speed into the forecast's unit.
	metersPerSecondToKmh = 3.6
)

// MetOffice reads forecasts from the Met Office DataHub. BaseURL is set only by tests.
type MetOffice struct {
	Opener  Opener
	Key     string
	BaseURL string
}

// metOfficeConditions maps the Met Office significant weather codes onto the shared vocabulary (the DataHub glossary, checked against the Nodeherder
// definition). 4 is not used by the service; a code not listed is unknown.
var metOfficeConditions = map[int]Condition{
	0: ConditionClear, 1: ConditionClear, 2: ConditionPartlyCloudy, 3: ConditionPartlyCloudy, 5: ConditionFog, 6: ConditionFog, 7: ConditionCloudy, 8: ConditionCloudy,
	9: ConditionShowers, 10: ConditionShowers, 11: ConditionDrizzle, 12: ConditionRain, 13: ConditionShowers, 14: ConditionShowers, 15: ConditionRain,
	16: ConditionSnow, 17: ConditionSnow, 18: ConditionSnow, 19: ConditionSnow, 20: ConditionSnow, 21: ConditionSnow, 22: ConditionSnow, 23: ConditionSnow,
	24: ConditionSnow, 25: ConditionSnow, 26: ConditionSnow, 27: ConditionSnow, 28: ConditionThunderstorm, 29: ConditionThunderstorm, 30: ConditionThunderstorm,
}

type metOfficeSeries struct {
	Features []struct {
		Properties struct {
			TimeSeries []map[string]any `json:"timeSeries"`
		} `json:"properties"`
	} `json:"features"`
}

func (m *MetOffice) base() string {
	if m.BaseURL != "" {
		return m.BaseURL
	}
	return metOfficeHost
}

// Forecast reads the hourly and the daily series for the place. The hourly one is required; a daily one that fails leaves the days out, because the
// brief reads the hours. A refused key on either is an error. Only the place's rounded coordinates are sent.
func (m *MetOffice) Forecast(ctx context.Context, p Place) (Forecast, error) {
	if !p.Valid() {
		return Forecast{}, ErrInvalidPlace
	}
	if strings.TrimSpace(m.Key) == "" {
		return Forecast{}, fmt.Errorf("%w: no key is set", ErrCredential)
	}
	r := p.Rounded()
	loc, _ := time.LoadLocation(metOfficeZone)
	var hourly, daily metOfficeSeries
	if err := m.get(ctx, "hourly", r, &hourly); err != nil {
		return Forecast{}, err
	}
	f := Forecast{Place: r, Timezone: metOfficeZone, FetchedAt: time.Now().UTC(), Attribution: MetOfficeAttribution, Hours: metOfficeHours(hourly)}
	if len(f.Hours) == 0 {
		return Forecast{}, fmt.Errorf("%w: the answer has no usable hours", ErrUnavailable)
	}
	if err := m.get(ctx, "daily", r, &daily); err != nil {
		if errors.Is(err, ErrCredential) {
			return Forecast{}, err
		}
		return f, nil
	}
	f.Days = metOfficeDays(daily, loc, r)
	return f, nil
}

// metOfficeHours reads the hourly series, at most maxHours; a row without a readable time is skipped.
func metOfficeHours(s metOfficeSeries) []Hour {
	var out []Hour
	for _, row := range metOfficeRows(s) {
		if len(out) == maxHours {
			break
		}
		t, ok := metOfficeTime(row["time"])
		if !ok {
			continue
		}
		out = append(out, Hour{
			Time: t, Condition: metOfficeCondition(row["significantWeatherCode"]),
			Temperature: within(number(row["screenTemperature"]), minTemperature, maxTemperature), FeelsLike: within(number(row["feelsLikeTemperature"]), minTemperature, maxTemperature),
			PrecipitationProbability: within(number(row["probOfPrecipitation"]), 0, 100),
			Wind:                     within(scaled(number(row["windSpeed10m"]), metersPerSecondToKmh), 0, maxWind),
			Night:                    isMetOfficeNight(row["significantWeatherCode"]),
		})
	}
	return out
}

// metOfficeDays reads the daily series, at most maxDays, dated in the service's zone. The service gives no sunrise or sunset, so they are worked out for
// the place.
func metOfficeDays(s metOfficeSeries, loc *time.Location, p Place) []Day {
	var out []Day
	for _, row := range metOfficeRows(s) {
		if len(out) == maxDays {
			break
		}
		t, ok := metOfficeTime(row["time"])
		if !ok {
			continue
		}
		rise, set := sunTimes(t.In(loc), p)
		out = append(out, Day{
			Sunrise: rise, Sunset: set,
			Date: t.In(loc).Format("2006-01-02"), Condition: metOfficeCondition(row["daySignificantWeatherCode"]),
			High: within(number(row["dayMaxScreenTemperature"]), minTemperature, maxTemperature), Low: within(number(row["nightMinScreenTemperature"]), minTemperature, maxTemperature),
			PrecipitationProbability: within(number(row["dayProbabilityOfPrecipitation"]), 0, 100),
		})
	}
	return out
}

func (m *MetOffice) get(ctx context.Context, which string, p Place, into *metOfficeSeries) error {
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(p.Latitude, 'f', 1, 64))
	q.Set("longitude", strconv.FormatFloat(p.Longitude, 'f', 1, 64))
	q.Set("excludeParameterMetadata", "true")
	q.Set("includeLocationName", "true")
	return fetchJSON(ctx, m.Opener, Request{URL: m.base() + "/sitespecific/v0/point/" + which + "?" + q.Encode(), Header: map[string]string{"Accept": "application/json", "apikey": strings.TrimSpace(m.Key)}}, into)
}

func metOfficeRows(s metOfficeSeries) []map[string]any {
	if len(s.Features) == 0 {
		return nil
	}
	return s.Features[0].Properties.TimeSeries
}

// metOfficeTime reads the service's times, which come without seconds ("2026-10-28T12:00Z").
func metOfficeTime(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02T15:04Z07:00", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// isMetOfficeNight is true for the codes the service uses only after dark: 0 (clear night) and 2 (partly cloudy night). Their day twins, 1 and 3, map to the same words.
func isMetOfficeNight(v any) bool {
	n := number(v)
	return n != nil && (int(*n) == 0 || int(*n) == 2)
}

func metOfficeCondition(v any) Condition {
	if n := number(v); n != nil {
		if c, ok := metOfficeConditions[int(*n)]; ok {
			return c
		}
	}
	return ConditionUnknown
}

// number reads a JSON number; anything else (absent, null, text) is unknown.
func number(v any) *float64 {
	if f, ok := v.(float64); ok {
		return &f
	}
	return nil
}

func scaled(v *float64, by float64) *float64 {
	if v == nil {
		return nil
	}
	s := *v * by
	return &s
}
