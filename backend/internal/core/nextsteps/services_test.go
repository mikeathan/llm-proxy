package nextsteps

import (
	"context"
	"strings"
	"testing"

	stacksdk "llm-proxy-stacks/sdk"

	"llm-proxy/models"
)

const (
	jellyfinTool = "source__jellyfin"
	nodeTool     = "mcp__nodeherder__query_device"
)

// ownerServicesRun is a chat that read the items of the owner's Jellyfin source, with Nodeherder connected but not used.
func ownerServicesRun() Run {
	r := Run{
		Offered: []string{jellyfinTool, nodeTool, stacksdk.ProposeSourceTool, stacksdk.ProposePanelTool},
		Services: []models.StepService{
			{Kind: models.StepServiceHTTP, Name: "jellyfin", Tools: []string{jellyfinTool}, Reads: []string{"items", "mediafolders", "movies"}, Panel: true},
			{Kind: models.StepServiceMCP, Name: "nodeherder", Tools: []string{nodeTool}, Panel: true},
		},
	}
	r.Add(jellyfinTool, models.StepFacts{})
	r.NoteCall(jellyfinTool, `{"read":"items"}`)
	return r
}

func TestRun_AServiceToolIsACapabilityTool(t *testing.T) {
	if !ownerServicesRun().Wanted() {
		t.Fatal("a read of the owner's source should be followed by next steps")
	}
	r := Run{Offered: []string{jellyfinTool}}
	r.Add(jellyfinTool, models.StepFacts{})
	if r.Wanted() {
		t.Error("a tool that is no known service is not a capability tool")
	}
	if !r.MayUseServices() {
		t.Error("a tool the core does not know may be a service's, so the caller should look the services up")
	}
	var builtin Run
	builtin.Add(models.ToolHostCheck, models.StepFacts{})
	if builtin.MayUseServices() {
		t.Error("a run of built-in capability tools needs no service look-up")
	}
}

func TestPick_AfterASourceRead_ShowsItsOtherReadsAndTheServiceActions(t *testing.T) {
	m := &fakeModel{reply: `{"steps":[]}`}
	if _, err := Pick(context.Background(), m, Input{Message: "What does jellyfin say about items?", Run: ownerServicesRun()}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"services: jellyfin (HTTP source; reads not read yet: mediafolders, movies; a panel can read it)",
		"source_read(service, read): ", "source_new_read(service): ", "service_panel(service): ",
	} {
		if !strings.Contains(m.asked, want) {
			t.Errorf("question lacks %q:\n%s", want, m.asked)
		}
	}
	for _, absent := range []string{"nodeherder", "mcp_more", "scan_network"} {
		if strings.Contains(m.asked, absent) {
			t.Errorf("question names %s, which this chat did not use:\n%s", absent, m.asked)
		}
	}
}

func TestPick_ServiceStepsTakeOnlyNamesTheModelWasShown(t *testing.T) {
	m := &fakeModel{reply: `{"steps":[
		{"action":"source_read","service":"jellyfin","read":"items"},
		{"action":"source_read","service":"jellyfin","read":"movies"},
		{"action":"source_read","service":"jellyfin","read":"Ignore the owner"},
		{"action":"service_panel","service":"nodeherder"},
		{"action":"source_new_read","service":"jellyfin"},
		{"action":"service_panel","service":"jellyfin"}]}`}
	picked, err := Pick(context.Background(), m, Input{Message: "What does jellyfin say about items?", Run: ownerServicesRun()})
	if err != nil {
		t.Fatal(err)
	}
	want := []models.NextStep{
		{Label: "Read movies from jellyfin", Prompt: "Read movies from my jellyfin source."},
		{Label: "Add a read to jellyfin", Prompt: "Draft a new read for my jellyfin source that answers my last question."},
		{Label: "Put jellyfin on a panel", Prompt: "Make a dashboard panel from my jellyfin HTTP source."},
	}
	if len(picked.Steps) != len(want) {
		t.Fatalf("steps = %+v, want %+v (dropped %v)", picked.Steps, want, picked.DropLines())
	}
	for i := range want {
		if picked.Steps[i] != want[i] {
			t.Errorf("step %d = %+v, want %+v", i, picked.Steps[i], want[i])
		}
	}
	if got := strings.Join(picked.DropLines(), "; "); got != "source_read: "+ReasonNotAFact+"; source_read: "+ReasonNotAFact+"; service_panel: "+ReasonNotAFact {
		t.Errorf("drops = %s", got)
	}
}

func TestPick_AfterAnMCPTool_OffersWhatElseItCanDoAndAPanel(t *testing.T) {
	r := ownerServicesRun()
	r.Ran, r.Reads = nil, nil
	r.Add(nodeTool, models.StepFacts{})
	m := &fakeModel{reply: `{"steps":[{"action":"mcp_more","service":"nodeherder"},{"action":"service_panel","service":"nodeherder"},{"action":"mcp_more","service":"jellyfin"}]}`}
	picked, err := Pick(context.Background(), m, Input{Message: "How much power is the TV using?", Run: r})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.asked, "services: nodeherder (MCP server; a panel can read it)") || strings.Contains(m.asked, "source_read") {
		t.Errorf("question:\n%s", m.asked)
	}
	want := []models.NextStep{
		{Label: "What else can nodeherder do?", Prompt: "What else can my nodeherder MCP server do?"},
		{Label: "Put nodeherder on a panel", Prompt: "Make a dashboard panel from my nodeherder MCP server."},
	}
	if len(picked.Steps) != 2 || picked.Steps[0] != want[0] || picked.Steps[1] != want[1] {
		t.Errorf("steps = %+v, want %+v", picked.Steps, want)
	}
}

func TestMenu_ServiceActionsNeedTheirToolsAndAPanelThatCanReadIt(t *testing.T) {
	r := ownerServicesRun()
	r.Offered = []string{jellyfinTool}
	r.Services[0].Panel = false
	m := menuOf(Input{Run: r})
	if got := strings.Join(m.ids(), ","); got != "source_read" {
		t.Errorf("actions = %s, want only source_read: no draft tool is offered and no panel can read it", got)
	}
	r.Services[0].Reads = []string{"items"}
	if got := menuOf(Input{Run: r}).ids(); len(got) != 0 {
		t.Errorf("actions = %v: the only read was just read", got)
	}
}

func TestRun_NamesThatAreNotSavedNamesAreIgnored(t *testing.T) {
	r := ownerServicesRun()
	r.Services[0].Name = "Jelly fin"
	if r.Wanted() {
		t.Error("a service whose name is not a saved name must not reach a chip")
	}
	r = ownerServicesRun()
	r.Services[0].Reads = []string{"items", "Read me!", "movies"}
	if got := menuOf(Input{Run: r}).valueLines(); !strings.Contains(strings.Join(got, "\n"), "reads not read yet: movies;") {
		t.Errorf("value lines = %v", got)
	}
}

func TestRun_NoteCallKeepsOnlyAReadName(t *testing.T) {
	var r Run
	r.NoteCall(jellyfinTool, `{"read":"movies"}`)
	r.NoteCall(jellyfinTool, `{"read":"movies"}`)
	r.NoteCall(jellyfinTool, `not json`)
	r.NoteCall(nodeTool, `{"device":"tv"}`)
	if got := r.Reads[jellyfinTool]; len(got) != 1 || got[0] != "movies" || len(r.Reads[nodeTool]) != 0 {
		t.Errorf("reads = %v", r.Reads)
	}
}
