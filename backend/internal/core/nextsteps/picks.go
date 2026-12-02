package nextsteps

import (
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

// steps turns the model's answer into chips: only picks of an action the model was shown, with values that are facts it was shown, at
// most maxSteps, none twice, none that repeats the owner's message or only runs again a tool that just ran.
func (m menu) steps(answer string, in Input) []models.NextStep {
	picks, ok := parsePicks(answer)
	if !ok {
		return nil
	}
	var out []models.NextStep
	for _, p := range picks {
		if len(out) == maxSteps {
			break
		}
		step, ok := m.step(p, in)
		if ok && !slices.ContainsFunc(out, func(s models.NextStep) bool { return s.Prompt == step.Prompt }) {
			out = append(out, step)
		}
	}
	return out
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

func (m menu) step(p pick, in Input) (models.NextStep, bool) {
	i := slices.IndexFunc(m.actions, func(a action) bool { return a.id == strings.TrimSpace(p.Action) })
	if i < 0 {
		return models.NextStep{}, false
	}
	a := m.actions[i]
	v, ok := m.checked(a, p)
	if !ok || a.justRan(in.Run) {
		return models.NextStep{}, false
	}
	run := in.Run
	run.Facts = m.facts
	step := models.NextStep{Label: a.label(v, run), Prompt: a.prompt(v, run)}
	if sameWords(step.Prompt, in.Message) {
		return models.NextStep{}, false
	}
	return step, true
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
	return v, true
}

// sameWords reports whether two sentences say the same once case, spacing and a final full stop are set aside.
func sameWords(a, b string) bool {
	norm := func(s string) string {
		return strings.TrimSuffix(strings.ToLower(strings.Join(strings.Fields(s), " ")), ".")
	}
	return norm(a) == norm(b)
}
