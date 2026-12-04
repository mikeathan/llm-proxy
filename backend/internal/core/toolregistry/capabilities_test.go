package toolregistry

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

func TestOffers_ListsAHiddenToolWithItsFix(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	on := false
	r.Use(Module{
		Handlers:  map[string]ToolHandler{models.ToolRadioDigest: Handle(func(context.Context, struct{}) (any, error) { return "ok", nil })},
		Available: func(context.Context) bool { return on },
		Fix:       "Switch the Radio module on.",
	})
	if listed, _ := r.ListTools(context.Background()); hasTool(listed, models.ToolRadioDigest) {
		t.Fatal("radio_digest must be hidden while its module is off")
	}
	var found *capabilities.Offer
	for _, o := range r.Offers(context.Background()) {
		if o.Name == models.ToolRadioDigest {
			found = &o
		}
	}
	if found == nil || found.Available || found.Fix != "Switch the Radio module on." {
		t.Fatalf("offer = %+v, want present, unavailable, with its fix", found)
	}
	on = true
	for _, o := range r.Offers(context.Background()) {
		if o.Name == models.ToolRadioDigest && (!o.Available || o.Fix != "") {
			t.Errorf("once on it is available with no fix, got %+v", o)
		}
	}
}

func TestCapabilitiesTool_ReadsOnlyAndNamesWhatIsOff(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	r.Use(Module{
		Handlers:  map[string]ToolHandler{models.ToolRadioDigest: Handle(func(context.Context, struct{}) (any, error) { return "ok", nil })},
		Available: func(context.Context) bool { return false },
		Fix:       "Switch the Radio module on.",
	})
	out, err := r.handlers[models.ToolCapabilities](context.Background(), "{}")
	if err != nil {
		t.Fatal(err)
	}
	text, _ := out.(string)
	if !strings.Contains(text, "radio_digest: not available. Switch the Radio module on.") {
		t.Errorf("capabilities output lacks the radio line:\n%s", text)
	}
	if spec, ok := models.SpecOf(models.ToolCapabilities); !ok || spec.Effect != models.EffectReadOnly || spec.Reach != models.ReachNone || spec.Gate != models.GateNone {
		t.Errorf("capabilities must be read-only with no reach and no gate, got %+v", spec)
	}
}

// In a chat the tool says what the model is shown, not what the registry holds: a tool a guardrail, the agent profile or
// the window fit hides reads as not available with where to turn it on, and a tool from outside the registry (an MCP
// server, a stack, delegate) that the chat is shown is listed as available, by name with a fixed summary (never its own
// description, which may be an MCP server's text).
func TestCapabilitiesTool_SaysWhatTheChatIsShown(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	r.HiddenFix = func(_ context.Context, name string) string {
		if name == models.ToolTerminalExecute {
			return "A guardrail setting turns this off."
		}
		return ""
	}
	shown := map[string]bool{models.ToolCapabilities: true, "mcp_weather": true}
	out, err := r.handlers[models.ToolCapabilities](models.WithShownTools(context.Background(), shown), "{}")
	if err != nil {
		t.Fatal(err)
	}
	text, _ := out.(string)
	for _, want := range []string{
		models.ToolTerminalExecute + ": not available. A guardrail setting turns this off.",
		models.ToolNotifyUser + ": not available. Not available in this chat.",
		"mcp_weather: Offered to this chat from outside the built-in tools",
		models.ToolCapabilities + ": ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("capabilities output lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, models.ToolCapabilities+": not available") {
		t.Errorf("a tool the chat is shown must read as available:\n%s", text)
	}
}

// With the panel wired, the tool answers by area: an overview with no area, one area's lines for an id, the flat list for area=tools, and
// a refusal that names the areas for anything else (ADR-0107).
func TestCapabilitiesTool_AnswersByArea(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	r.Areas = func(context.Context) (capabilities.Panel, error) {
		return capabilities.Panel{Areas: []capabilities.Area{{ID: "network", Title: "Network", Items: []capabilities.Item{{Label: "Scan", Status: capabilities.StatusReady}}}}}, nil
	}
	ask := func(args string) string {
		out, err := r.handlers[models.ToolCapabilities](context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		text, _ := out.(string)
		return text
	}
	if text := ask("{}"); !strings.Contains(text, "network: Network") || strings.Contains(text, "Scan") {
		t.Errorf("overview:\n%s", text)
	}
	if text := ask(`{"area":" Network "}`); !strings.Contains(text, "Ready: Scan") {
		t.Errorf("an area's lines (case and spaces ignored):\n%s", text)
	}
	if text := ask(`{"area":"tools"}`); !strings.Contains(text, models.ToolCapabilities+": ") {
		t.Errorf("area=tools is the flat list:\n%s", text)
	}
	if text := ask(`{"area":"fridge"}`); !strings.Contains(text, `No area "fridge". The areas are: network`) {
		t.Errorf("an unknown area says which there are:\n%s", text)
	}
	// What the panel's lines leave out comes with the area that needs it: the granted folders with files, the on profiles with network.
	r.Areas = func(context.Context) (capabilities.Panel, error) {
		return capabilities.Panel{Areas: []capabilities.Area{{ID: "files", Title: "Files"}, {ID: "network", Title: "Network"}}}, nil
	}
	r.GrantedFolders = func(context.Context) []models.FolderGrant {
		return []models.FolderGrant{{Path: "/srv/media", Mode: models.GrantRead}}
	}
	r.ScanProfiles = func() []capabilities.Profile {
		return []capabilities.Profile{{Name: "quick-sweep", Label: "Quick sweep", Purpose: "Finds live hosts.", Sends: "pings", On: true}}
	}
	if text := ask(`{"area":"files"}`); !strings.Contains(text, "/srv/media") {
		t.Errorf("area=files must carry the granted folder paths the file tools take:\n%s", text)
	}
	if text := ask(`{"area":"network"}`); !strings.Contains(text, "quick-sweep") {
		t.Errorf("area=network must carry the scan profile names network_scan takes as its mode:\n%s", text)
	}
	if text := ask(`{"area":"files"}`); strings.Contains(text, "quick-sweep") {
		t.Errorf("only the files area carries folders:\n%s", text)
	}
	r.Areas = func(context.Context) (capabilities.Panel, error) { return capabilities.Panel{}, errors.New("down") }
	if text := ask("{}"); !strings.Contains(text, models.ToolCapabilities+": ") {
		t.Errorf("a panel that cannot be built falls back to the flat list:\n%s", text)
	}
}

// Without the list (a caller outside an agent run) the tool keeps the registry's own view.
func TestCapabilitiesTool_WithoutTheShownListKeepsTheRegistryView(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	out, _ := r.handlers[models.ToolCapabilities](context.Background(), "{}")
	if text, _ := out.(string); strings.Contains(text, models.ToolNotifyUser+": not available") {
		t.Errorf("with no shown list notify_user stays available:\n%s", text)
	}
}

func hasTool(list []proxy.Tool, name string) bool {
	for _, t := range list {
		if t.Function.Name == name {
			return true
		}
	}
	return false
}

// draft_setup writes nothing: it returns the draft text, refuses what an unattended run cannot do, and is hidden in an unattended run.
func TestDraftSetupTool_ReturnsADraftAndSavesNothing(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	r.ValidTrigger = func(models.TriggerConfig) error { return nil }
	args := `{"name":"nightly","task":"Look at findings.","trigger_type":"cron","trigger_value":"0 2 * * *","tools":["capabilities"],"when":"when a device joins"}`
	out, err := r.handlers[models.ToolDraftSetup](context.Background(), args)
	if err != nil {
		t.Fatal(err)
	}
	res, ok := out.(models.DraftResult)
	if !ok || res.Draft.Name != "nightly" || len(res.Draft.Tools) != 1 {
		t.Fatalf("result = %#v, want a DraftResult carrying the draft", out)
	}
	text := res.Text
	for _, want := range []string{"Draft (not saved)", "nightly", "cannot save it", "when a device joins"} {
		if !strings.Contains(text, want) {
			t.Errorf("draft lacks %q:\n%s", want, text)
		}
	}
	if _, err := r.handlers[models.ToolDraftSetup](context.Background(), `{"name":"x","task":"y","trigger_type":"cron","trigger_value":"0 2 * * *","tools":["no_such_tool"]}`); err == nil {
		t.Error("a draft naming an unknown tool must be refused")
	}
	if _, err := r.handlers[models.ToolDraftSetup](models.WithUnattendedRun(context.Background()), args); err == nil {
		t.Error("an unattended run must not draft a setup")
	}
	// A refused draft is a plain error the model can fix, never the terminal "operator action required" that stops the loop calling the tool.
	_, err = r.handlers[models.ToolDraftSetup](context.Background(), `{"name":"x","task":"y","trigger_type":"cron","trigger_value":"bad","tools":["capabilities"]}`)
	r.ValidTrigger = func(tc models.TriggerConfig) error {
		if tc.Value == "bad" {
			return errors.New("bad cron")
		}
		return nil
	}
	if _, err = r.handlers[models.ToolDraftSetup](context.Background(), `{"name":"x","task":"y","trigger_type":"cron","trigger_value":"bad","tools":["capabilities"]}`); err == nil || errors.Is(err, models.ErrToolUnavailable) {
		t.Errorf("a bad schedule: err = %v, want a plain error", err)
	}
	if _, err = r.handlers[models.ToolDraftSetup](context.Background(), `{"name":"x","task":"y","trigger_type":"cron","trigger_value":"0 2 * * *","tools":["capabilities"]}`); err != nil {
		t.Errorf("a corrected draft in the same run must succeed: %v", err)
	}
	var counted []string
	r.DraftRefused = func(_ context.Context, tool, kind string) { counted = append(counted, tool+"/"+kind) }
	_, _ = r.handlers[models.ToolDraftSetup](context.Background(), `{"name":"x","task":"y","trigger_type":"cron","trigger_value":"0 2 * * *","tools":["radio_digest"]}`)
	if len(counted) != 1 || counted[0] != "radio_digest/tool_unknown" {
		t.Errorf("a refusal is counted by tool and kind: %v", counted)
	}
	r.ValidTrigger = nil
	if _, err := r.handlers[models.ToolDraftSetup](context.Background(), args); err == nil {
		t.Error("with no scheduler check wired, nothing is drafted")
	}
}

// A draft is checked against what an unattended run of this workspace is offered, so a tool its guardrails switch off cannot be put in one.
func TestDraftSetupTool_UsesTheAppsUnattendedOffers(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	r.ValidTrigger = func(models.TriggerConfig) error { return nil }
	r.DraftOffers = func(context.Context) []capabilities.Offer {
		return []capabilities.Offer{{Name: models.ToolCapabilities, Available: false, Fix: "Switched off in guardrails."}}
	}
	_, err := r.handlers[models.ToolDraftSetup](context.Background(), `{"name":"x","task":"y","trigger_type":"manual","tools":["capabilities"]}`)
	if err == nil || !strings.Contains(err.Error(), "Switched off in guardrails") {
		t.Errorf("err = %v, want the guardrail fix", err)
	}
}

func TestCapabilitiesTool_ListsScanProfilesAndWhichAreOff(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	r.ScanProfiles = func() []capabilities.Profile {
		return []capabilities.Profile{
			{Name: "ports", Purpose: "Open TCP ports.", Sends: "One connection attempt per port.", On: true},
			{Name: "checks", On: false, Fix: "Ask the operator to switch it on."},
		}
	}
	out, err := r.handlers[models.ToolCapabilities](context.Background(), "{}")
	if err != nil {
		t.Fatal(err)
	}
	text, _ := out.(string)
	for _, want := range []string{"ports: Open TCP ports. Sends: One connection attempt per port.", "checks: off. Ask the operator to switch it on."} {
		if !strings.Contains(text, want) {
			t.Errorf("capabilities output lacks %q:\n%s", want, text)
		}
	}
}

// The tool answers "what folders may you use" from the granted folders of the workspace in its context, and says nothing when there are none.
func TestCapabilitiesTool_ListsTheGrantedFolders(t *testing.T) {
	r := NewLocalToolRegistry(nil, nil, nil, nil, nil, nil)
	r.GrantedFolders = func(ctx context.Context) []models.FolderGrant {
		if models.GetWorkspaceID(ctx) != "workspace-1" {
			return nil
		}
		return []models.FolderGrant{{Path: "/home/me/Documents", Mode: models.GrantRead}}
	}
	out, err := r.handlers[models.ToolCapabilities](models.WithWorkspaceID(context.Background(), "workspace-1"), "{}")
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := out.(string); !strings.Contains(text, "/home/me/Documents: read only") {
		t.Errorf("the granted folder is missing:\n%s", text)
	}
	other, _ := r.handlers[models.ToolCapabilities](models.WithWorkspaceID(context.Background(), "workspace-2"), "{}")
	if text, _ := other.(string); strings.Contains(text, "Folders the owner granted") {
		t.Errorf("another workspace must not read the folder section:\n%s", text)
	}
}
