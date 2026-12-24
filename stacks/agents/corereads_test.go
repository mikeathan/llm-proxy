package agents

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

type fakeWeather struct {
	view stacksdk.WeatherView
	err  error
	asks []int
}

func (f *fakeWeather) NextHours(_ context.Context, n int) (stacksdk.WeatherView, error) {
	f.asks = append(f.asks, n)
	return f.view, f.err
}

func sunnyView() stacksdk.WeatherView {
	return stacksdk.WeatherView{
		Place:       "Hometown",
		Attribution: "Powered by a test",
		Hours: []stacksdk.WeatherHour{
			{Time: "2026-12-05T14:00:00Z", Condition: "cloudy", HasTemperature: true, Temperature: 0, HasRainChance: true, RainChance: 5},
			{Time: "2026-12-05T15:00:00Z", Condition: "rain", HasTemperature: true, Temperature: 9.5, HasWind: true, WindKmh: 12},
		},
		Days: []stacksdk.WeatherDay{{Date: "2026-12-05", Condition: "cloudy", HasHigh: true, High: 10.7, HasLow: true, Low: 7.8, HasRainChance: true, RainChance: 6, Sunrise: "2026-12-05T07:50:00Z", Sunset: "2026-12-05T15:52:00Z"}},
	}
}

func startedWithWeather(t *testing.T, w stacksdk.Weather) *Stack {
	t.Helper()
	h := newMCPHost().host()
	h.Weather = w
	s := New()
	if err := s.Start(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	return s
}

const weatherPanel = `{"title":"Weather today","every":900,"pieces":[
 {"kind":"number","title":"Next hour","tool":"weather","args":{"hours":2},"path":"hours[1].temperature","unit":"°C"},
 {"kind":"table","title":"Days","tool":"weather","path":"days","columns":[{"label":"Day","path":"date"},{"label":"High","path":"high","unit":"°C"}]}]}`

// The weather alone never offers propose_panel: the tool costs bytes on every request, and a weather-only panel repeats the dashboard's Weather card. Once
// something else can be read the tool is offered, and the weather may be combined with it (ADR-0118).
func TestCoreReads_TheWeatherAloneDoesNotOfferProposePanel(t *testing.T) {
	s := startedWithWeather(t, &fakeWeather{view: sunnyView()})
	tools, _ := s.ListTools(t.Context())
	if names := toolNames(tools); slices.Contains(names, ProposePanelTool) || slices.Contains(names, "weather") {
		t.Fatalf("with only the weather to read, no panel tool and no second weather tool: %v", names)
	}
}

func TestCoreReads_AWeatherPieceRidesAlongWithAnotherRead(t *testing.T) {
	ts, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s := startedWithWeather(t, &fakeWeather{view: sunnyView()})
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	tools, _ := s.ListTools(t.Context())
	if names := toolNames(tools); !slices.Contains(names, ProposePanelTool) || slices.Contains(names, "weather") {
		t.Fatalf("a readable source offers propose_panel, and the stack never offers a second weather tool: %v", names)
	}
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(weatherPanel))
	if err != nil || res.IsError || res.Card.Kind != PanelCardKind {
		t.Fatalf("propose: %v %+v", err, res)
	}
	if strings.Contains(string(res.Card.Data), "Hometown") || strings.Contains(res.Text, "Hometown") {
		t.Error("the place's name never reaches the model or the card")
	}
}

func TestCoreReads_TheAnswerHasTheChatToolsKeysAndLeavesOutThePlace(t *testing.T) {
	s := startedWithWeather(t, &fakeWeather{view: sunnyView()})
	res, err := s.callTool(t.Context(), "weather", nil, callHow{})
	if err != nil || res.IsError {
		t.Fatalf("%v %+v", err, res)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(res.Text), &got); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Text, "Hometown") || got["place"] != nil {
		t.Errorf("the place stays out: %s", res.Text)
	}
	hours := got["hours"].([]any)
	first := hours[0].(map[string]any)
	// A known 0 °C is a number, not a missing value; a value the service did not give is absent, never zero.
	if v, ok := first["temperature"]; !ok || v.(float64) != 0 {
		t.Errorf("a known zero is kept: %v", first)
	}
	if _, ok := first["wind_kmh"]; ok {
		t.Errorf("an unknown wind is left out: %v", first)
	}
	for k := range first {
		if !slices.Contains(stacksdk.WeatherAnswerHourKeys, k) {
			t.Errorf("hour key %q is not in the shared contract %v", k, stacksdk.WeatherAnswerHourKeys)
		}
	}
	day := got["days"].([]any)[0].(map[string]any)
	for _, k := range stacksdk.WeatherAnswerDayKeys {
		if _, ok := day[k]; !ok {
			t.Errorf("a day has %q: %v", k, day)
		}
	}
}

func TestCoreReads_HoursAreBoundedAndDefaultToTheWholeAnswer(t *testing.T) {
	f := &fakeWeather{view: sunnyView()}
	s := startedWithWeather(t, f)
	for _, args := range []string{"", `{"hours":500}`, `{"hours":-1}`, `{"hours":3}`} {
		if _, err := s.callTool(t.Context(), "weather", json.RawMessage(args), callHow{}); err != nil {
			t.Fatal(err)
		}
	}
	want := []int{stacksdk.MaxWeatherHours, stacksdk.MaxWeatherHours, stacksdk.MaxWeatherHours, 3}
	if !slices.Equal(f.asks, want) {
		t.Errorf("hours asked %v, want %v", f.asks, want)
	}
}

// With no weather set up the draft is refused in fixed words, never drawn as an empty card.
func TestCoreReads_NotSetUpIsARefusalInFixedWords(t *testing.T) {
	s := startedWithWeather(t, &fakeWeather{err: stacksdk.Errorf(stacksdk.CodeUnavailable, stacksdk.WeatherNotSetUp)})
	res, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(weatherPanel))
	if !res.IsError || res.Card.Kind != "" || !strings.Contains(res.Text, "not set up") {
		t.Errorf("%+v", res)
	}
}

// A host that gave no Weather port leaves weather unreadable, and the refusal says what a panel can read.
func TestCoreReads_WithoutThePortTheRefusalNamesWhatIsReadable(t *testing.T) {
	s, _ := startedStack(t)
	if _, err := s.callTool(t.Context(), "weather", nil, callHow{}); err == nil {
		t.Error("without the port there is nothing to read")
	}
	status, out := call(t, s, http.MethodPost, RoutePanelPreview, weatherPanel)
	if status == http.StatusOK {
		t.Errorf("preview must refuse: %v", out)
	}
}

// The closed list: a name here needs its port declared by the manifest and a line in ADR-0118. Adding one is a decision, not a convenience.
func TestCoreReads_TheListIsClosedAndEveryNameHasItsPort(t *testing.T) {
	if got := CoreReadNames(); !slices.Equal(got, []string{"weather", "machine"}) {
		t.Fatalf("the panel-readable core reads are %v: a new one needs an ADR (ADR-0118) and a port in the manifest", got)
	}
	if !slices.Contains(New().Manifest().Requires, stacksdk.PortWeather) {
		t.Error("weather is read through the Weather port, which the manifest must require")
	}
	if !slices.Contains(New().Manifest().Requires, stacksdk.PortMachine) {
		t.Error("the machine is read through the Machine port, which the manifest must require")
	}
}

// A refusal says what a panel can read, so the model picks one instead of improvising (it once looked up the owner's address to find the weather).
func TestCoreReads_TheRefusalNamesWhatAPanelCanRead(t *testing.T) {
	s := startedWithWeather(t, &fakeWeather{view: sunnyView()})
	res, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"x","pieces":[{"kind":"number","title":"t","tool":"fetch_url","path":"a"}]}`))
	if !res.IsError || !strings.Contains(res.Text, "weather") || !strings.Contains(res.Text, "never look up the owner's place") {
		t.Errorf("the refusal names the readable tools and forbids guessing the place: %q", res.Text)
	}
}

func TestCoreReads_TheDescriptionsPointAtTheCoreReadAndForbidGuessingThePlace(t *testing.T) {
	for name, d := range map[string]string{"propose_panel": proposePanelTool(nil, nil).Description, "propose_source": proposeSourceTool().Description} {
		if !strings.Contains(d, "weather") || !strings.Contains(d, "place") || len(d) > stacksdk.MaxDynamicToolDescription {
			t.Errorf("%s (%d bytes): %s", name, len(d), d)
		}
	}
}
