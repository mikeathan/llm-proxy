package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

// A core read is data the core already holds and a panel may read, besides an MCP server's tools and an HTTP source's reads (ADR-0118). It is not a
// tool of the chat: the chat has its own built-in tool for it, and the stack never offers a second. Each one is read through a port the manifest
// declares, so the stack gains no way past the core's own limits, and the list is closed: a name is added with an ADR line, its port and a test
// (TestCoreReads_TheListIsClosedAndEveryNameHasItsPort).
const coreWeatherTool = "weather"

// CoreReadNames is the closed list of core reads a panel may name, in the order they are shown.
func CoreReadNames() []string { return []string{coreWeatherTool} }

// coreWeatherSchema is the one argument of the weather read: how many of the next hours, at most the port's bound.
const coreWeatherSchema = `{"type":"object","properties":{"hours":{"type":"integer","description":"how many of the next hours, 1 to 12; default 12"}}}`

// coreReadTools are the core reads this host can serve now, as the data tools a panel may name. Nothing is offered when the host gave no port.
func coreReadTools(t *toolsState) []stacksdk.DynamicTool {
	if t == nil || t.host.Weather == nil {
		return nil
	}
	return []stacksdk.DynamicTool{{
		Name: coreWeatherTool, Title: "Weather at your saved place", Source: "core",
		Description: "The weather at the owner's saved place: hours (time, condition, temperature in °C, rain_chance %, wind_kmh) and days (date, condition, high, low, rain_chance). The same keys as the weather tool. The place's name is never in it.",
		Schema:      json.RawMessage(coreWeatherSchema),
	}}
}

// panelData is what a panel may name: the data tools of the servers and sources, then the core reads. propose_panel, the preview, a saved panel and
// its refresh all use this one list.
func panelData(t *toolsState, set settings) []stacksdk.DynamicTool {
	return append(dataTools(t, set), coreReadTools(t)...)
}

// weatherDay and weatherHour are the answer's items; a value the service did not give is left out, never zero.
type weatherHour struct {
	Time        string   `json:"time"`
	Condition   string   `json:"condition"`
	Temperature *float64 `json:"temperature,omitempty"`
	RainChance  *float64 `json:"rain_chance,omitempty"`
	WindKmh     *float64 `json:"wind_kmh,omitempty"`
}

type weatherDay struct {
	Date       string   `json:"date"`
	Condition  string   `json:"condition"`
	High       *float64 `json:"high,omitempty"`
	Low        *float64 `json:"low,omitempty"`
	RainChance *float64 `json:"rain_chance,omitempty"`
}

// weatherAnswer is what a weather read returns: the hours and days, and, only when the reading is the last one that worked, how old it is and that the
// service could not be reached just now. The place's name and the service's attribution text are not part of it.
type weatherAnswer struct {
	Hours      []weatherHour `json:"hours,omitempty"`
	Days       []weatherDay  `json:"days,omitempty"`
	Stale      bool          `json:"stale,omitempty"`
	AgeMinutes int           `json:"age_minutes,omitempty"`
}

func known(has bool, v float64) *float64 {
	if !has {
		return nil
	}
	return &v
}

// readCore answers one core read. The weather's failures are the port's fixed sentences, said as the tool's own error so a draft is refused in words
// and never drawn as an empty card; a transient failure is never taken for "not set up".
func (s *Stack) readCore(ctx context.Context, t *toolsState, name string, args json.RawMessage) (stacksdk.ToolResult, error) {
	if name != coreWeatherTool || t.host.Weather == nil {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeNotFound, "the tool is not offered now: its server or source is off or gone")
	}
	hours, ok := weatherHours(args)
	if !ok {
		return stacksdk.ToolResult{IsError: true, Text: "the arguments must be an object, optionally with hours"}, nil
	}
	view, err := t.host.Weather.NextHours(ctx, hours)
	if err != nil {
		return stacksdk.ToolResult{IsError: true, Text: weatherFailure(err)}, nil
	}
	body, err := json.Marshal(weatherAnswerOf(view))
	if err != nil {
		return stacksdk.ToolResult{IsError: true, Text: msgWeatherUnread}, nil
	}
	return stacksdk.ToolResult{Text: string(body)}, nil
}

// msgWeatherUnread is the fixed sentence for a weather read that failed for any reason but "not set up".
const msgWeatherUnread = "weather could not be read"

// weatherHours is the hours a read asks for: none, zero, negative or past the port's bound is the whole bound. ok is false for arguments that are not an object.
func weatherHours(args json.RawMessage) (hours int, ok bool) {
	var in struct {
		Hours int `json:"hours"`
	}
	if len(args) > 0 && json.Unmarshal(args, &in) != nil {
		return 0, false
	}
	if in.Hours <= 0 || in.Hours > stacksdk.MaxWeatherHours {
		return stacksdk.MaxWeatherHours, true
	}
	return in.Hours, true
}

// weatherFailure is the port's own fixed sentence for an unavailable service ("not set up" included), and a fixed one for anything else.
func weatherFailure(err error) string {
	var se *stacksdk.Error
	if errors.As(err, &se) && se.Code == stacksdk.CodeUnavailable {
		return se.Message
	}
	return msgWeatherUnread
}

// weatherAnswerOf shapes the port's view as the panel read's answer: no place, no attribution text, an unknown value left out.
func weatherAnswerOf(view stacksdk.WeatherView) weatherAnswer {
	out := weatherAnswer{Stale: view.Stale, AgeMinutes: view.AgeMinutes}
	for _, h := range view.Hours {
		out.Hours = append(out.Hours, weatherHour{Time: h.Time, Condition: h.Condition, Temperature: known(h.HasTemperature, h.Temperature), RainChance: known(h.HasRainChance, h.RainChance), WindKmh: known(h.HasWind, h.WindKmh)})
	}
	for _, d := range view.Days {
		out.Days = append(out.Days, weatherDay{Date: d.Date, Condition: d.Condition, High: known(d.HasHigh, d.High), Low: known(d.HasLow, d.Low), RainChance: known(d.HasRainChance, d.RainChance)})
	}
	return out
}

// maxNamesShown bounds the readable names a refusal lists.
const maxNamesShown = 12

// notReadable is the refusal of a piece whose tool a panel cannot read, worded so the model picks a tool that can be read instead of improvising: it
// lists what is offered, and says the owner's place is never to be looked up (a refusal once sent a model to an IP-address service for it).
func notReadable(tool string, names map[string]bool) string {
	list := make([]string, 0, len(names))
	for n := range names {
		list = append(list, n)
	}
	slices.Sort(list)
	if len(list) > maxNamesShown {
		list = list[:maxNamesShown]
	}
	have := "nothing is connected for a panel to read yet"
	if len(list) > 0 {
		have = "a panel can read: " + strings.Join(list, ", ")
	}
	return fmt.Sprintf("%q is not something a panel can read; %s. A panel reads only a tool of an MCP server set to Allow, an HTTP source, or the weather tool (the owner's saved place: never look up the owner's place)", stacksdk.CleanText(tool, 80), have)
}

// unknownPieceTool is the refusal of the first piece that names a tool nothing offers (a tool that is offered but asks first gets its own words), or "".
func unknownPieceTool(p panels.Panel, data []stacksdk.DynamicTool, names map[string]bool) string {
	for _, pc := range p.Pieces {
		offered := slices.ContainsFunc(data, func(d stacksdk.DynamicTool) bool { return d.Name == pc.Tool })
		if pc.Tool != "" && !offered {
			return notReadable(pc.Tool, names)
		}
	}
	return ""
}
