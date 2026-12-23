package agents

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// argPath is one argument a tool's schema offers: the document that gives it a value of the wrong kind, and the name a refusal must use.
type argPath struct{ name, doc, wrong string }

// wrongArgs lists every argument of a schema, nested ones too, each in a document where only it is of the wrong kind.
func wrongArgs(t *testing.T, schema map[string]any, name string, wrap func(string) string) []argPath {
	t.Helper()
	props, _ := schema["properties"].(map[string]any)
	var out []argPath
	for key, raw := range props {
		prop := raw.(map[string]any)
		at := strings.TrimPrefix(name+"."+key, ".")
		in := func(v string) string { return wrap(fmt.Sprintf(`{%q:%s}`, key, v)) }
		switch prop["type"] {
		case "object":
			out = append(out, argPath{at, in(`["x"]`), "an object"})
			out = append(out, wrongArgs(t, prop, at, in)...)
		case "array":
			out = append(out, argPath{at, in(`"x"`), "a list"})
			items, _ := prop["items"].(map[string]any)
			list := func(v string) string { return in("[" + v + "]") }
			if items["type"] == "object" {
				out = append(out, wrongArgs(t, items, at+"[0]", list)...)
			} else if items != nil {
				out = append(out, argPath{at + "[0]", list(`["x"]`), ""})
			}
		default:
			out = append(out, argPath{at, in(`["Today's Weather"]`), ""})
		}
	}
	return out
}

// Every argument a drafting tool's schema offers is one its code reads, and a value of the wrong kind is answered with that argument's name: a model that is
// told only what the whole must be changes everything but the field that is wrong (conv_20261223134018).
func TestDraftTools_ARefusalNamesTheArgumentOfTheWrongKind(t *testing.T) {
	s, _, _ := startedWithScript(t)
	schemas := map[string]string{
		ProposePanelTool: proposePanelSchema, ProposeBoardTool: string(boardSchema()), ProposeWidgetTool: proposeWidgetSchema, ProposeScriptTool: proposeScriptSchema,
		ProposeWatchTool: proposeWatchSchema, ProposeMCPReadTool: proposeMCPReadSchema, ProposeSourceTool: proposeSourceSchema, CheckSetupTool: checkSetupSchema,
	}
	for tool, raw := range schemas {
		var schema map[string]any
		if err := json.Unmarshal([]byte(raw), &schema); err != nil {
			t.Fatal(err)
		}
		args := wrongArgs(t, schema, "", func(s string) string { return s })
		if len(args) < 2 {
			t.Errorf("%s: only %d arguments found in its schema", tool, len(args))
		}
		for _, a := range args {
			res, err := s.CallDynamic(t.Context(), tool, json.RawMessage(a.doc))
			if err != nil {
				t.Errorf("%s %s: %v", tool, a.doc, err)
				continue
			}
			if strings.HasSuffix(a.name, "args") { // the tool's own arguments, free in shape: checked once the draft names the tool (below)
				continue
			}
			if !res.IsError || !strings.Contains(res.Text, a.name+" must be "+a.wrong) {
				t.Errorf("%s %s\n  answers %.200q\n  and does not say what %s must be", tool, a.doc, res.Text, a.name)
			}
		}
	}
}

// The call of conv_20261223134018, as the model sent it three times.
func TestProposePanel_AListForALabelIsNamed(t *testing.T) {
	s := startedWithWeather(t, &fakeWeather{view: sunnyView()})
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(
		`{"title":"Today's Weather","pieces":[{"kind":"table","label":["Today's Weather"],"tool":"weather","path":"data[0]","columns":[{"label":"Time","path":"time"}],"value":[]}]}`))
	if err != nil || !res.IsError {
		t.Fatalf("%v %+v", err, res)
	}
	for _, want := range []string{"pieces[0].label must be text, not a list", "pieces[0].value must be text, not a list"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("%q does not say %q", res.Text, want)
		}
	}
}

// A model often names an item's kind and nothing else, to see what there is: that is a list of that kind, not a fault.
func TestCheckSetup_AKindWithoutANameListsThatKind(t *testing.T) {
	s, _, _ := startedWithScript(t)
	for _, args := range []string{`{"kind":"source"}`, `{"kind":"source","name":" "}`} {
		res, err := s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(args))
		if err != nil || res.IsError || !strings.Contains(res.Text, `"router"`) {
			t.Errorf("%s: %v %+v", args, err, res)
		}
	}
	res, _ := s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"panel"}`))
	if res.IsError || strings.Contains(res.Text, "router") {
		t.Errorf("only the panels are listed: %+v", res)
	}
	res, _ = s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"name":"router"}`))
	if res.IsError || !strings.Contains(res.Text, `"reads"`) {
		t.Errorf("a name one item has is that item: %+v", res)
	}
	res, _ = s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"panel","name":"nope"}`))
	if !res.IsError || !strings.Contains(res.Text, "there are none") {
		t.Errorf("an empty list is said in words: %+v", res)
	}
}

// The arguments of the tool a draft reads are free in shape but always an object; models send them as text, or as a list.
func TestDraftTools_ArgsThatAreNotAnObjectAreNamed(t *testing.T) {
	s, _ := startedWithDevices(t)
	for _, bad := range []string{`"{\"text\":\"x\"}"`, `["x"]`} {
		for tool, doc := range map[string]string{
			ProposePanelTool:   `{"title":"T","pieces":[{"kind":"number","title":"N","tool":"%s","args":` + bad + `}]}`,
			ProposeMCPReadTool: `{"server":"files","name":"r","tool":"query_device","args":` + bad + `}`,
			ProposeScriptTool:  `{"request":"show it","calls":[{"name":"c","server":"files","tool":"query_device","args":` + bad + `,"fields":[{"label":"V","path":"v"}]}]}`,
		} {
			tools, _ := s.ListTools(t.Context())
			for _, tl := range tools {
				if strings.HasPrefix(tl.Name, "mcp__") {
					doc = strings.Replace(doc, "%s", tl.Name, 1)
				}
			}
			res, err := s.CallDynamic(t.Context(), tool, json.RawMessage(doc))
			if err != nil || !res.IsError || !strings.Contains(res.Text, "args must be") {
				t.Errorf("%s %s: %v %+v", tool, doc, err, res)
			}
		}
	}
}

func TestProposeMCPRead_AnUnknownServerIsAnsweredWithTheListedOnes(t *testing.T) {
	s, name := startedWithDevices(t)
	res, err := s.CallDynamic(t.Context(), ProposeMCPReadTool, json.RawMessage(`{"server":"","name":"r","tool":"x"}`))
	if err != nil || !res.IsError || !strings.Contains(res.Text, "the listed servers are: ") {
		t.Errorf("%s: %v %+v", name, err, res)
	}
}
