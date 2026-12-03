package nextsteps

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"llm-proxy/models"
)

// pick is one step as the model answers it. Every field is checked before it is used.
type pick struct {
	Action  string   `json:"action"`
	Address string   `json:"address"`
	Port    flexPort `json:"port"`
	Check   string   `json:"check"`
	Service string   `json:"service"`
	Read    string   `json:"read"`
}

// flexPort reads a port given as a number or as a string of digits; anything else is zero, which no fact has.
type flexPort int

func (p *flexPort) UnmarshalJSON(data []byte) error {
	var n int
	if err := json.Unmarshal(data, &n); err == nil {
		*p = flexPort(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(s))
		*p = flexPort(n)
	}
	return nil
}

// Why a pick was dropped, in fixed words: a log line says them, never a value the model wrote.
const (
	ReasonNotJSON       = "the answer is not a steps object"
	ReasonNotShown      = "not an action the model was shown"
	ReasonNotAFact      = "a value is not a fact the model was shown"
	ReasonJustRan       = "repeats a tool that just ran"
	ReasonOwnersMessage = "repeats the owner's message"
	ReasonTwice         = "same as an earlier step"
	ReasonOverLimit     = "over the limit of steps"
)

// Drop is a pick the code did not offer and why. Action is the id of an action the model was shown, or "" when it named none, so no
// text the model wrote reaches a log.
type Drop struct {
	Action string
	Reason string
}

// Picked is what one next-steps call gave: the action ids the model was shown, how many picks it answered, the steps kept with the
// action id of each, and the picks dropped. Only Steps reach the owner; the rest is for the log, so a log line can name every chip the
// owner was offered without a value the model wrote.
type Picked struct {
	Shown   []string
	Picks   int
	Steps   []models.NextStep
	Kept    []string
	Dropped []Drop
}

// DropLines is each dropped pick as "action: reason", for a log line.
func (p Picked) DropLines() []string {
	lines := make([]string, len(p.Dropped))
	for i, d := range p.Dropped {
		lines[i] = cmp.Or(d.Action, "-") + ": " + d.Reason
	}
	return lines
}

// steps turns the model's answer into chips: only picks of an action the model was shown, with values that are facts it was shown, at
// most maxSteps, none twice, none that repeats the owner's message or only runs again a tool that just ran. Every other pick is a Drop.
func (m menu) steps(answer string, in Input) Picked {
	out := Picked{Shown: m.ids()}
	picks, ok := parsePicks(answer)
	if !ok {
		out.Dropped = []Drop{{Reason: ReasonNotJSON}}
		return out
	}
	out.Picks = len(picks)
	for _, p := range picks {
		step, reason := m.keep(p, in, out.Steps)
		if reason != "" {
			out.Dropped = append(out.Dropped, Drop{Action: m.shownID(p.Action), Reason: reason})
			continue
		}
		out.Steps = append(out.Steps, step)
		out.Kept = append(out.Kept, m.shownID(p.Action))
	}
	return out
}

// keep is the step a pick makes when it may join kept, or the reason it may not.
func (m menu) keep(p pick, in Input, kept []models.NextStep) (models.NextStep, string) {
	if len(kept) == maxSteps {
		return models.NextStep{}, ReasonOverLimit
	}
	step, reason := m.step(p, in)
	if reason == "" && slices.ContainsFunc(kept, func(s models.NextStep) bool { return s.Prompt == step.Prompt }) {
		return models.NextStep{}, ReasonTwice
	}
	return step, reason
}

// shownID is the pick's action id when the model was shown that action, else "".
func (m menu) shownID(id string) string {
	id = strings.TrimSpace(id)
	if slices.ContainsFunc(m.actions, func(a action) bool { return a.id == id }) {
		return id
	}
	return ""
}

// ids is the action ids the model was shown.
func (m menu) ids() []string {
	ids := make([]string, len(m.actions))
	for i, a := range m.actions {
		ids[i] = a.id
	}
	return ids
}

// parsePicks reads the JSON object in the answer; a model may wrap it in a code fence or a sentence.
func parsePicks(answer string) ([]pick, bool) {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end <= start {
		return nil, false
	}
	var parsed struct {
		Steps []pick `json:"steps"`
	}
	if err := json.Unmarshal([]byte(answer[start:end+1]), &parsed); err != nil {
		return nil, false
	}
	return parsed.Steps, true
}

// step is the chip a pick makes, or the reason it makes none.
func (m menu) step(p pick, in Input) (models.NextStep, string) {
	i := slices.IndexFunc(m.actions, func(a action) bool { return a.id == strings.TrimSpace(p.Action) })
	if i < 0 {
		return models.NextStep{}, ReasonNotShown
	}
	a := m.actions[i]
	v, ok := m.checked(a, p)
	if !ok {
		return models.NextStep{}, ReasonNotAFact
	}
	if a.justRan(in.Run) {
		return models.NextStep{}, ReasonJustRan
	}
	run := in.Run
	run.Facts = m.facts
	step := models.NextStep{Label: a.label(v, run), Prompt: a.prompt(v, run)}
	if sameWords(step.Prompt, in.Message) {
		return models.NextStep{}, ReasonOwnersMessage
	}
	return step, ""
}

// checked keeps the values the action takes, each only when it is one of the facts shown.
func (m menu) checked(a action, p pick) (values, bool) {
	var v values
	address := strings.TrimSpace(p.Address)
	switch {
	case a.takes&valuePort != 0:
		i := slices.IndexFunc(m.facts.Ports, func(f models.StepPort) bool { return f.Address == address && f.Port == int(p.Port) })
		if i < 0 {
			return v, false
		}
		v.address, v.port, v.from = address, int(p.Port), m.facts.Ports[i].From
	case a.takes&valueAddress != 0:
		if !slices.ContainsFunc(m.facts.Devices, func(d models.StepDevice) bool { return d.Address == address }) {
			return v, false
		}
		v.address = address
	}
	if a.takes&valueCheck != 0 {
		i := slices.IndexFunc(m.facts.Checks, func(c models.StepCheck) bool { return c.ID == strings.TrimSpace(p.Check) })
		if i < 0 {
			return v, false
		}
		v.check = m.facts.Checks[i]
	}
	if a.takes&valueService != 0 && !m.checkedService(a, p, &v) {
		return v, false
	}
	return v, true
}

// sameWords reports whether two sentences say the same once case, spacing and a final full stop are set aside.
func sameWords(a, b string) bool {
	norm := func(s string) string {
		return strings.TrimSuffix(strings.ToLower(strings.Join(strings.Fields(s), " ")), ".")
	}
	return norm(a) == norm(b)
}
