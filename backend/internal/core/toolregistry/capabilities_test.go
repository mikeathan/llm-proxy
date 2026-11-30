package toolregistry

import (
	"context"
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

func hasTool(list []proxy.Tool, name string) bool {
	for _, t := range list {
		if t.Function.Name == name {
			return true
		}
	}
	return false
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
