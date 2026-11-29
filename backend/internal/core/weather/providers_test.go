package weather

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"llm-proxy/models"
)

// The shapes below are WeatherAPI.com's and the Met Office DataHub's real answers (field names as in the Nodeherder definitions they were checked against),
// cut to a few hours. They are fixtures, not live calls: the keyed services are checked live only with the owner's own key (the Settings test button).
const weatherAPIBody = `{"location":{"name":"Bristol","tz_id":"Europe/London"},
"forecast":{"forecastday":[
 {"date":"2026-10-28","day":{"maxtemp_c":16,"mintemp_c":9,"condition":{"code":1183},"daily_chance_of_rain":70,"daily_chance_of_snow":0},
  "astro":{"sunrise":"07:05 AM","sunset":"04:51 PM"},
  "hour":[{"time_epoch":1793188800,"temp_c":14,"wind_kph":18,"chance_of_rain":20,"condition":{"code":1003}},
          {"time_epoch":1793192400,"temp_c":13.5,"wind_kph":500.1,"chance_of_rain":80,"condition":{"code":1195}},
          {"time_epoch":1793196000,"temp_c":null,"wind_kph":9,"chance_of_rain":0,"condition":{"code":1012}}]},
 {"date":"2026-10-29","day":{"maxtemp_c":12,"mintemp_c":null,"condition":{"code":1000},"daily_chance_of_rain":5,"daily_chance_of_snow":30},
  "astro":{"sunrise":"No sunrise","sunset":"04:49 PM"},"hour":[]}]}}`

const metOfficeHourly = `{"features":[{"properties":{"location":{"name":"Bristol"},"timeSeries":[
 {"time":"2026-10-28T12:00Z","screenTemperature":14,"windSpeed10m":5,"significantWeatherCode":3,"probOfPrecipitation":10},
 {"time":"2026-10-28T13:00Z","screenTemperature":13.2,"windSpeed10m":10,"significantWeatherCode":15,"probOfPrecipitation":90},
 {"time":"2026-10-28T14:00Z","screenTemperature":null,"windSpeed10m":2,"significantWeatherCode":99,"probOfPrecipitation":0}]}}]}`

const metOfficeDaily = `{"features":[{"properties":{"timeSeries":[
 {"time":"2026-10-28T00:00Z","dayMaxScreenTemperature":16,"nightMinScreenTemperature":9,"daySignificantWeatherCode":3,"dayProbabilityOfPrecipitation":70},
 {"time":"2026-10-29T00:00Z","dayMaxScreenTemperature":12,"nightMinScreenTemperature":7,"daySignificantWeatherCode":12,"dayProbabilityOfPrecipitation":40}]}}]}`

// recorder is an Opener over a test server that keeps what it was asked.
type recorder struct {
	srv    *httptest.Server
	reqs   []*http.Request
	status map[string]int
	body   map[string]string
}

func newRecorder(t *testing.T, body map[string]string, status map[string]int) *recorder {
	t.Helper()
	r := &recorder{body: body, status: status}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.reqs = append(r.reqs, req)
		key := req.URL.Path
		if s := r.status[key]; s != 0 {
			w.WriteHeader(s)
			_, _ = w.Write([]byte("nope"))
			return
		}
		_, _ = w.Write([]byte(r.body[key]))
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *recorder) opener() Opener { return clientOpener{r.srv.Client()} }

var bristol = Place{Name: "Bristol", Latitude: 51.4545, Longitude: -2.5879}

func TestWeatherAPISendsTheKeyAndTheRoundedPlaceOnly(t *testing.T) {
	rec := newRecorder(t, map[string]string{"/v1/forecast.json": weatherAPIBody}, nil)
	w := &WeatherAPI{Opener: rec.opener(), Key: " SECRET-KEY ", BaseURL: rec.srv.URL}
	f, err := w.Forecast(context.Background(), bristol)
	if err != nil {
		t.Fatal(err)
	}
	q := rec.reqs[0].URL.Query()
	if q.Get("key") != "SECRET-KEY" || q.Get("q") != "51.5,-2.6" || q.Get("days") != "2" || q.Get("aqi") != "no" || q.Get("alerts") != "no" {
		t.Fatalf("query = %v", q)
	}
	if f.Place.Latitude != 51.5 || f.Timezone != "Europe/London" || f.Attribution != WeatherAPIAttribution {
		t.Fatalf("forecast = %+v", f)
	}
}

func TestWeatherAPIMapsTheAnswerAndKeepsGapsAsGaps(t *testing.T) {
	rec := newRecorder(t, map[string]string{"/v1/forecast.json": weatherAPIBody}, nil)
	f, err := (&WeatherAPI{Opener: rec.opener(), Key: "k", BaseURL: rec.srv.URL}).Forecast(context.Background(), bristol)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Hours) != 3 || f.Hours[0].Condition != ConditionPartlyCloudy || f.Hours[1].Condition != ConditionRain || f.Hours[2].Condition != ConditionUnknown {
		t.Fatalf("hours = %+v", f.Hours)
	}
	if f.Hours[1].Wind != nil || f.Hours[2].Temperature != nil || f.Hours[0].Temperature == nil || *f.Hours[0].Temperature != 14 {
		t.Errorf("an absurd wind and a null temperature are unknown, never zero or clamped: %+v", f.Hours)
	}
	if len(f.Days) != 2 || f.Days[0].Date != "2026-10-28" || f.Days[0].Condition != ConditionRain || *f.Days[0].PrecipitationProbability != 70 {
		t.Fatalf("days = %+v", f.Days)
	}
	if *f.Days[1].PrecipitationProbability != 30 || f.Days[1].Low != nil {
		t.Errorf("the larger of rain and snow chance, and a missing low stays unknown: %+v", f.Days[1])
	}
	if f.Days[0].Sunrise == nil || f.Days[0].Sunrise.Hour() != 7 || f.Days[1].Sunrise != nil || f.Days[1].Sunset == nil {
		t.Errorf("sunrise and sunset are read in the place's zone; text that is not a time is unknown: %+v", f.Days)
	}
}

func TestWeatherAPIConditionTableMatchesTheServicesCodes(t *testing.T) {
	for code, want := range map[int]Condition{1000: ConditionClear, 1006: ConditionCloudy, 1030: ConditionFog, 1063: ConditionShowers, 1087: ConditionThunderstorm, 1135: ConditionFog,
		1150: ConditionDrizzle, 1189: ConditionRain, 1210: ConditionSnow, 1243: ConditionShowers, 1276: ConditionThunderstorm, 1012: ConditionUnknown, 4242: ConditionUnknown} {
		if got := weatherAPICondition(code); got != want {
			t.Errorf("code %d = %s, want %s", code, got, want)
		}
	}
}

func TestMetOfficeSendsTheKeyInAHeaderAndConvertsWind(t *testing.T) {
	rec := newRecorder(t, map[string]string{"/sitespecific/v0/point/hourly": metOfficeHourly, "/sitespecific/v0/point/daily": metOfficeDaily}, nil)
	m := &MetOffice{Opener: rec.opener(), Key: "MET-KEY", BaseURL: rec.srv.URL}
	f, err := m.Forecast(context.Background(), bristol)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.reqs) != 2 || rec.reqs[0].Header.Get("apikey") != "MET-KEY" || rec.reqs[1].Header.Get("apikey") != "MET-KEY" {
		t.Fatalf("both calls carry the key in the apikey header: %d calls", len(rec.reqs))
	}
	for _, r := range rec.reqs {
		if strings.Contains(r.URL.String(), "MET-KEY") || r.URL.Query().Get("latitude") != "51.5" || r.URL.Query().Get("longitude") != "-2.6" {
			t.Errorf("the key never goes in the address, and the place is rounded: %s", r.URL)
		}
	}
	if f.Timezone != "Europe/London" || len(f.Hours) != 3 || f.Hours[0].Time != time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC) {
		t.Fatalf("forecast = %+v", f)
	}
	if got := *f.Hours[0].Wind; got != 18 { // 5 m/s
		t.Errorf("wind = %v km/h, want 18", got)
	}
	if f.Hours[0].Condition != ConditionPartlyCloudy || f.Hours[1].Condition != ConditionRain || f.Hours[2].Condition != ConditionUnknown || f.Hours[2].Temperature != nil {
		t.Errorf("hours = %+v", f.Hours)
	}
	if len(f.Days) != 2 || f.Days[0].Date != "2026-10-28" || *f.Days[0].High != 16 || *f.Days[1].Low != 7 || f.Days[1].Condition != ConditionRain {
		t.Errorf("days = %+v", f.Days)
	}
}

func TestMetOfficeKeepsTheHoursWhenOnlyTheDailyCallFails(t *testing.T) {
	rec := newRecorder(t, map[string]string{"/sitespecific/v0/point/hourly": metOfficeHourly}, map[string]int{"/sitespecific/v0/point/daily": 500})
	f, err := (&MetOffice{Opener: rec.opener(), Key: "k", BaseURL: rec.srv.URL}).Forecast(context.Background(), bristol)
	if err != nil || len(f.Hours) != 3 || len(f.Days) != 0 {
		t.Fatalf("hours without days, not a failure: %+v, %v", f, err)
	}
	rec = newRecorder(t, map[string]string{"/sitespecific/v0/point/hourly": metOfficeHourly}, map[string]int{"/sitespecific/v0/point/daily": 401})
	if _, err := (&MetOffice{Opener: rec.opener(), Key: "k", BaseURL: rec.srv.URL}).Forecast(context.Background(), bristol); !errors.Is(err, ErrCredential) {
		t.Errorf("a refused key on either call is an error: %v", err)
	}
	rec = newRecorder(t, nil, map[string]int{"/sitespecific/v0/point/hourly": 500})
	if _, err := (&MetOffice{Opener: rec.opener(), Key: "k", BaseURL: rec.srv.URL}).Forecast(context.Background(), bristol); !errors.Is(err, ErrUnavailable) {
		t.Errorf("no hours is unavailable: %v", err)
	}
}

func TestAKeyIsNeverInAnError(t *testing.T) {
	const key = "s3cr3t/key+value"
	failing := failingOpener{err: errors.New("Get \"https://api.weatherapi.com/v1/forecast.json?key=" + url.QueryEscape(key) + "&q=1,2\": dial tcp: lookup failed for " + key)}
	for name, f := range map[string]Forecaster{
		"weatherapi": &WeatherAPI{Opener: failing, Key: key},
		"met office": &MetOffice{Opener: failing, Key: key},
	} {
		_, err := f.Forecast(context.Background(), bristol)
		if err == nil || strings.Contains(err.Error(), key) || strings.Contains(err.Error(), url.QueryEscape(key)) {
			t.Errorf("%s: the key leaked or no error: %v", name, err)
		}
		if !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s: want ErrUnavailable, got %v", name, err)
		}
	}
}

type failingOpener struct{ err error }

func (f failingOpener) Open(context.Context, Request) (*http.Response, error) { return nil, f.err }

func TestARefusedKeyIsACredentialErrorAndStaysUnavailableToo(t *testing.T) {
	for _, code := range []int{401, 403} {
		rec := newRecorder(t, nil, map[string]int{"/v1/forecast.json": code})
		_, err := (&WeatherAPI{Opener: rec.opener(), Key: "k", BaseURL: rec.srv.URL}).Forecast(context.Background(), bristol)
		if !errors.Is(err, ErrCredential) || !errors.Is(err, ErrUnavailable) {
			t.Errorf("HTTP %d: %v", code, err)
		}
	}
	rec := newRecorder(t, nil, map[string]int{"/v1/forecast.json": 429})
	if _, err := (&WeatherAPI{Opener: rec.opener(), Key: "k", BaseURL: rec.srv.URL}).Forecast(context.Background(), bristol); errors.Is(err, ErrCredential) || !errors.Is(err, ErrUnavailable) {
		t.Errorf("a rate limit is not a credential problem: %v", err)
	}
}

func TestAKeyedServiceWithNoKeyNeverReachesTheNetwork(t *testing.T) {
	rec := newRecorder(t, nil, nil)
	for _, f := range []Forecaster{&WeatherAPI{Opener: rec.opener(), BaseURL: rec.srv.URL}, &MetOffice{Opener: rec.opener(), Key: "  ", BaseURL: rec.srv.URL}} {
		if _, err := f.Forecast(context.Background(), bristol); !errors.Is(err, ErrCredential) {
			t.Errorf("%T: %v", f, err)
		}
	}
	if len(rec.reqs) != 0 {
		t.Error("nothing is sent without a key")
	}
}

func TestTheTableListsTheSameServicesAsTheModelsEnum(t *testing.T) {
	var table []string
	for _, s := range Specs() {
		table = append(table, string(s.ID))
	}
	var enum []string
	for _, id := range models.WeatherProviderIDs() {
		enum = append(enum, string(id))
	}
	if strings.Join(table, ",") != strings.Join(enum, ",") {
		t.Fatalf("registry %v and models %v must list the same services in the same order", table, enum)
	}
	for _, s := range Specs() {
		if s.RequiresKey && s.KeyHelp == "" {
			t.Errorf("%s needs a key but says nowhere to get one", s.ID)
		}
		if got := s.New(nil, "k"); got == nil {
			t.Errorf("%s makes nothing", s.ID)
		}
	}
}
