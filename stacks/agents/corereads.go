package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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

// coreMachineTool is this computer's CPU, memory and two fixed volumes as numbers (ADR-0118, amended). A panel may read it, and so may a value watch.
const coreMachineTool = "machine"

// CoreReadNames is the closed list of core reads a panel may name, in the order they are shown.
func CoreReadNames() []string { return []string{coreWeatherTool, coreMachineTool} }

// isCoreRead says whether name is one of the closed list.
func isCoreRead(name string) bool { return slices.Contains(CoreReadNames(), name) }

// coreWeatherSchema is the one argument of the weather read: how many of the next hours, at most the port's bound.
const coreWeatherSchema = `{"type":"object","properties":{"hours":{"type":"integer","description":"how many of the next hours, 1 to 12; default 12"}}}`

// coreMachineSchema takes no argument: the answer is the same few numbers every time.
const coreMachineSchema = `{"type":"object","properties":{}}`

// coreReadTools are the core reads this host can serve now, as the data tools a panel may name: one for each port the host gave, none without it.
func coreReadTools(t *toolsState) []stacksdk.DynamicTool {
	if t == nil {
		return nil
	}
	var out []stacksdk.DynamicTool
	if t.host.Weather != nil {
		out = append(out, stacksdk.DynamicTool{
			Name: coreWeatherTool, Title: "Weather at your saved place", Source: "core",
			Description: "The weather at the owner's saved place: hours (time, condition, temperature and feels_like in °C, rain_chance %, wind_kmh) and days (date, condition, high, low, rain_chance, sunrise, sunset). The same keys as the weather tool. The place's name is never in it.",
			Schema:      json.RawMessage(coreWeatherSchema),
		})
	}
	if t.host.Machine != nil {
		out = append(out, stacksdk.DynamicTool{
			Name: coreMachineTool, Title: "This computer's use", Source: "core",
			Description: "This computer now: cpu_percent, memory_percent (percent in use) and disks.system / disks.home (used_percent, free_gb, total_gb). A value that could not be read is absent. No path or name is in it.",
			Schema:      json.RawMessage(coreMachineSchema),
		})
	}
	return out
}

// panelData is what a panel may name: the data tools of the servers and sources, then the core reads. propose_panel, the preview, a saved panel and
// its refresh all use this one list.
func panelData(t *toolsState, set settings) []stacksdk.DynamicTool {
	return append(append(dataTools(t, set), scriptTools(set)...), coreReadTools(t)...)
}

// weatherPieces is how the weather is shown when a draft names only the tool: now, today, and the next hours as a chart and a table. A value the service leaves
// out takes its piece with it (panels.Compose).
func weatherPieces(args json.RawMessage) []panels.Piece {
	const now, today = "hours[0].", "days[0]."
	number := func(title, path, unit string) panels.Piece {
		return panels.Piece{Kind: panels.KindNumber, Title: title, Path: path, Unit: unit}
	}
	out := []panels.Piece{
		{Kind: panels.KindText, Title: "Conditions", Path: now + "condition"},
		number("Temperature now", now+"temperature", "°C"), number("Rain chance now", now+"rain_chance", "%"),
		number("Today high", today+"high", "°C"), number("Today low", today+"low", "°C"),
		{Kind: panels.KindChart, Title: weatherChart, Path: "hours", X: "time", Value: "temperature", Unit: "°C"},
		{Kind: panels.KindTable, Title: "Next hours", Path: "hours", Columns: []panels.Column{
			{Label: "Time", Path: "time"}, {Label: "Conditions", Path: "condition"}, {Label: "Temperature", Path: "temperature", Unit: "°C"},
			{Label: "Rain chance", Path: "rain_chance", Unit: "%"}, {Label: "Wind", Path: "wind_kmh", Unit: "km/h"},
		}},
	}
	for i := range out {
		out[i].Tool, out[i].Args = coreWeatherTool, args
	}
	return out
}

// weatherDay and weatherHour are the answer's items; a value the service did not give is left out, never zero.
type weatherHour struct {
	Time        string   `json:"time"`
	Condition   string   `json:"condition"`
	Temperature *float64 `json:"temperature,omitempty"`
	FeelsLike   *float64 `json:"feels_like,omitempty"`
	RainChance  *float64 `json:"rain_chance,omitempty"`
	WindKmh     *float64 `json:"wind_kmh,omitempty"`
}

type weatherDay struct {
	Date       string   `json:"date"`
	Condition  string   `json:"condition"`
	High       *float64 `json:"high,omitempty"`
	Low        *float64 `json:"low,omitempty"`
	RainChance *float64 `json:"rain_chance,omitempty"`
	Sunrise    string   `json:"sunrise,omitempty"`
	Sunset     string   `json:"sunset,omitempty"`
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
	if name == coreMachineTool && t.host.Machine != nil {
		return readMachine(ctx, t.host.Machine), nil
	}
	if name != coreWeatherTool || t.host.Weather == nil {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeNotFound, "the tool is not offered now: its server or source is off or gone")
	}
	hours, err := weatherHours(args)
	if err != nil {
		return refuse(argsRefused, err, "Pass hours, or nothing"), nil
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

// msgMachineUnread is the fixed sentence for a machine read that failed: nothing the core or the system said crosses.
const msgMachineUnread = "this computer's use could not be read"

// machineDisk is one fixed volume's numbers in the answer.
type machineDisk struct {
	UsedPercent float64 `json:"used_percent"`
	FreeGB      float64 `json:"free_gb"`
	TotalGB     float64 `json:"total_gb"`
}

// machineAnswer is what a machine read answers: a value that could not be read is left out, never zero, and a volume is keyed by its fixed name, so a path
// to it stays the same when the other one is missing.
type machineAnswer struct {
	CPUPercent    *float64               `json:"cpu_percent,omitempty"`
	MemoryPercent *float64               `json:"memory_percent,omitempty"`
	Disks         map[string]machineDisk `json:"disks,omitempty"`
}

// readMachine answers one machine read through the port.
func readMachine(ctx context.Context, m stacksdk.Machine) stacksdk.ToolResult {
	view, err := m.Now(ctx)
	if err != nil {
		return stacksdk.ToolResult{IsError: true, Text: msgMachineUnread}
	}
	out := machineAnswer{CPUPercent: known(view.HasCPU, view.CPUPercent), MemoryPercent: known(view.HasMemory, view.MemoryPercent)}
	for _, d := range view.Disks {
		if d.Name != stacksdk.MachineDiskSystem && d.Name != stacksdk.MachineDiskHome {
			continue
		}
		if out.Disks == nil {
			out.Disks = map[string]machineDisk{}
		}
		out.Disks[d.Name] = machineDisk{UsedPercent: d.UsedPercent, FreeGB: d.FreeGB, TotalGB: d.TotalGB}
	}
	body, err := json.Marshal(out)
	if err != nil {
		return stacksdk.ToolResult{IsError: true, Text: msgMachineUnread}
	}
	return stacksdk.ToolResult{Text: string(body)}
}

// msgWeatherUnread is the fixed sentence for a weather read that failed for any reason but "not set up".
const msgWeatherUnread = "weather could not be read"

// weatherHours is the hours a read asks for: none, zero, negative or past the port's bound is the whole bound. The error names an argument that cannot be read.
func weatherHours(args json.RawMessage) (int, error) {
	var in struct {
		Hours int `json:"hours"`
	}
	if err := stacksdk.DecodeArgs(args, &in); err != nil {
		return 0, err
	}
	if in.Hours <= 0 || in.Hours > stacksdk.MaxWeatherHours {
		return stacksdk.MaxWeatherHours, nil
	}
	return in.Hours, nil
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
		out.Hours = append(out.Hours, weatherHour{Time: h.Time, Condition: h.Condition, Temperature: known(h.HasTemperature, h.Temperature), FeelsLike: known(h.HasFeelsLike, h.FeelsLike), RainChance: known(h.HasRainChance, h.RainChance), WindKmh: known(h.HasWind, h.WindKmh)})
	}
	for _, d := range view.Days {
		out.Days = append(out.Days, weatherDay{Date: d.Date, Condition: d.Condition, High: known(d.HasHigh, d.High), Low: known(d.HasLow, d.Low), RainChance: known(d.HasRainChance, d.RainChance), Sunrise: d.Sunrise, Sunset: d.Sunset})
	}
	return out
}

// maxNamesShown bounds the readable names a refusal lists.
const maxNamesShown = 12

// readableNames is names in the order a refusal lists them, at most maxNamesShown. The core's reads come first: a long list is cut at its end, and the weather
// was the name that fell off it.
func readableNames(names []string) []string {
	list := slices.Clone(names)
	slices.SortFunc(list, func(a, b string) int {
		switch core := isCoreRead(a); {
		case core == isCoreRead(b):
			return strings.Compare(a, b)
		case core:
			return -1
		}
		return 1
	})
	return list[:min(len(list), maxNamesShown)]
}

// notReadable is the refusal of a piece whose tool a panel cannot read, worded so the model picks a tool that can be read instead of improvising: it
// lists what is offered, and says the owner's place is never to be looked up (a refusal once sent a model to an IP-address service for it).
func notReadable(tool string, names map[string]bool) string {
	list := readableNames(slices.Collect(maps.Keys(names)))
	have := "nothing is connected for a panel to read yet"
	if len(list) > 0 {
		have = "a panel can read: " + strings.Join(list, ", ")
	}
	if tool == "" {
		return "a piece names no tool. A piece holds no readings of its own: it names the tool that is read again at each refresh; " + have
	}
	return fmt.Sprintf("%q is not something a panel can read; %s. A panel reads only a tool of an MCP server set to Allow, an HTTP source, this computer's use (machine) or the weather tool (the owner's saved place: never look up the owner's place)", stacksdk.CleanText(tool, 80), have)
}

// unknownPieceTool is the refusal of the first piece that names a tool nothing offers or no tool at all (one that is offered but asks first gets its own words), or "".
func unknownPieceTool(p panels.Panel, data []stacksdk.DynamicTool, names map[string]bool) string {
	for _, pc := range p.Pieces {
		offered := slices.ContainsFunc(data, func(d stacksdk.DynamicTool) bool { return d.Name == pc.Tool })
		if !offered {
			return notReadable(pc.Tool, names)
		}
	}
	return ""
}
