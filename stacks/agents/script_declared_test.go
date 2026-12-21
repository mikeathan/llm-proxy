package agents

import (
	"encoding/json"
	"testing"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
)

const gardenAnswers = `{"garden":{"values":[{"value":5.599999904632568}]},"rooms":{"list":[{"name":"attic","t":21.44},{"name":"hall","t":19}]}}`

var gardenCalls = []scriptCall{
	{Name: "garden", Fields: []mcpclient.ReadField{{Label: "temperature", Path: "values[0].value", Unit: "°C"}}},
	{Name: "rooms", Fields: []mcpclient.ReadField{{Label: "t", Path: "list[*].t", Unit: "°C"}}},
}

func unitsOf(t *testing.T, output string) []string {
	t.Helper()
	p, why := scriptPanel(savedScript{ID: "s", Title: "S"}, json.RawMessage(output))
	if why != "" {
		t.Fatal(why)
	}
	p = withDeclaredUnits(p, json.RawMessage(output), declaredInCalls(gardenCalls, json.RawMessage(gardenAnswers)))
	var units []string
	for _, pc := range p.Pieces {
		if pc.Kind == panels.KindTable {
			for _, c := range pc.Columns {
				units = append(units, c.Unit)
			}
			continue
		}
		units = append(units, pc.Unit)
	}
	return units
}

// A number a script printed as it read it keeps the unit its field was declared with; one it changed gets none, because a wrong unit is worse.
func TestDeclaredUnits_OnlyForAValuePrintedAsItWasRead(t *testing.T) {
	cases := map[string]struct {
		output string
		want   []string
	}{
		"as read":              {`{"garden_temperature":5.599999904632568}`, []string{"°C"}},
		"rounded":              {`{"garden_temperature":5.6}`, []string{"°C"}},
		"rounded to a whole":   {`{"garden_temperature":6}`, []string{"°C"}},
		"converted":            {`{"garden_temperature":42.08}`, []string{""}},
		"another thing":        {`{"count":5.6}`, []string{""}},
		"in a record's record": {`{"garden":{"temperature":5.6}}`, []string{"°C"}},
		"a table's column":     {`[{"name":"attic","t":21.4},{"name":"hall","t":19}]`, []string{"", "°C"}},
		"a key's own unit":     {`{"temperature_seconds":5.6}`, []string{"seconds"}},
	}
	for name, c := range cases {
		got := unitsOf(t, c.output)
		if len(got) != len(c.want) {
			t.Fatalf("%s: %q", name, got)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: %q, want %q", name, got, c.want)
			}
		}
	}
}

func TestDeclaredUnits_TwoUnitsThatBothFitGiveNone(t *testing.T) {
	declared := []declaredValue{{label: "temperature", unit: "°C", numbers: []float64{5}}, {label: "temperature", unit: "°F", numbers: []float64{5}}}
	if got := unitOf("temperature", 5, declared); got != "" {
		t.Errorf("%q", got)
	}
}
