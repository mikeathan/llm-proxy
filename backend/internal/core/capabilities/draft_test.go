package capabilities

import (
	"errors"
	"strings"
	"testing"

	"llm-proxy/models"
)

// unattendedOffers is what an automation run is shown: the host check is hidden there (G4) and says why.
func unattendedOffers() []Offer {
	return append(fixture(), Offer{Name: models.ToolHostCheck, Description: "Check this computer.", Available: false, Fix: "Checking this computer works in your own chat."})
}

func okTrigger(models.TriggerConfig) error { return nil }

func goodRequest() DraftRequest {
	return DraftRequest{
		Name:         "nightly-scan",
		Task:         "Scan 192.168.1.50 and report anything new.",
		TriggerType:  "cron",
		TriggerValue: "0 2 * * *",
		Tools:        []string{models.ToolNetworkScan},
	}
}

func TestNewDraft_BuildsWhatSaveWillWrite(t *testing.T) {
	d, err := NewDraft(unattendedOffers(), okTrigger, goodRequest())
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "nightly-scan" || d.Trigger.Type != models.TriggerType("cron") || d.Trigger.Value != "0 2 * * *" || len(d.Tools) != 1 {
		t.Errorf("draft = %+v", d)
	}
}

func TestNewDraft_RefusesWhatAnAutomationCannotDo(t *testing.T) {
	cases := map[string]struct {
		edit func(*DraftRequest)
		want error
	}{
		"unknown tool": {func(r *DraftRequest) { r.Tools = []string{"no_such_tool"} }, ErrUnknownTool},
		"tool is off":  {func(r *DraftRequest) { r.Tools = []string{models.ToolRadioDigest} }, ErrToolUnavailable},
		"host check":   {func(r *DraftRequest) { r.Tools = []string{models.ToolHostCheck} }, ErrToolUnavailable},
		"no name":      {func(r *DraftRequest) { r.Name = " " }, ErrDraftIncomplete},
		"no task":      {func(r *DraftRequest) { r.Task = "" }, ErrDraftIncomplete},
		"no tools":     {func(r *DraftRequest) { r.Tools = nil }, ErrDraftIncomplete},
		"unknown kind": {func(r *DraftRequest) { r.TriggerType = "on_event" }, ErrBadTrigger},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			req := goodRequest()
			c.edit(&req)
			if _, err := NewDraft(unattendedOffers(), okTrigger, req); !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
		})
	}
}

// The name becomes the automation's id and its task file (<name>.md): only what the create route accepts, so Save never fails on it.
func TestNewDraft_TheNameIsOneTheCreateRouteAccepts(t *testing.T) {
	for _, bad := range []string{"Nightly scan", "../x", "a/b", "scan.md", strings.Repeat("a", 65), "héllo"} {
		req := goodRequest()
		req.Name = bad
		if _, err := NewDraft(unattendedOffers(), okTrigger, req); !errors.Is(err, ErrBadName) {
			t.Errorf("%q: err = %v, want ErrBadName", bad, err)
		}
	}
	req := goodRequest()
	req.Name = "nightly-scan_1"
	if _, err := NewDraft(unattendedOffers(), okTrigger, req); err != nil {
		t.Errorf("a plain name: %v", err)
	}
}

// What the request log records about a refusal: its kind and, for a tool, the tool's name. Never the request's own words.
func TestRefusalOf_NamesTheKindAndTheToolOnly(t *testing.T) {
	cases := []struct {
		edit       func(*DraftRequest)
		tool, kind string
	}{
		{func(r *DraftRequest) { r.Tools = []string{models.ToolRadioDigest} }, models.ToolRadioDigest, RefusedToolOff},
		{func(r *DraftRequest) { r.Tools = []string{models.ToolHostCheck} }, models.ToolHostCheck, RefusedToolOff},
		{func(r *DraftRequest) { r.Tools = []string{"no_such_tool"} }, "no_such_tool", RefusedToolUnknown},
		{func(r *DraftRequest) { r.Tools = []string{"Please scan my \"router\" now!"} }, "other", RefusedToolUnknown},
		{func(r *DraftRequest) { r.TriggerType = "on_event" }, "", RefusedSchedule},
		{func(r *DraftRequest) { r.Name = "a b" }, "", RefusedName},
		{func(r *DraftRequest) { r.Task = "" }, "", RefusedIncomplete},
	}
	for _, c := range cases {
		req := goodRequest()
		c.edit(&req)
		_, err := NewDraft(unattendedOffers(), okTrigger, req)
		if tool, kind := RefusalOf(err); tool != c.tool || kind != c.kind {
			t.Errorf("%v: RefusalOf = (%q, %q), want (%q, %q)", err, tool, kind, c.tool, c.kind)
		}
	}
	if tool, kind := RefusalOf(nil); tool != "" || kind != "" {
		t.Error("no error, nothing to record")
	}
}

func TestNewDraft_TheOffToolRefusalCarriesItsFix(t *testing.T) {
	req := goodRequest()
	req.Tools = []string{models.ToolRadioDigest}
	_, err := NewDraft(unattendedOffers(), okTrigger, req)
	if err == nil || !strings.Contains(err.Error(), "Switch the Radio module on") {
		t.Errorf("err = %v, want the fix in the refusal", err)
	}
}

func TestNewDraft_TheSchedulersOwnCheckDecidesTheTrigger(t *testing.T) {
	bad := func(models.TriggerConfig) error { return errors.New("cron: bad field") }
	if _, err := NewDraft(unattendedOffers(), bad, goodRequest()); !errors.Is(err, ErrBadTrigger) {
		t.Errorf("err = %v, want ErrBadTrigger", err)
	}
}

func TestNewDraft_AnEventWordingIsApproximatedAndSaid(t *testing.T) {
	req := goodRequest()
	req.When = "when a new device joins"
	d, err := NewDraft(unattendedOffers(), okTrigger, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Notes) != 1 || !strings.Contains(d.Notes[0], "schedule") || !strings.Contains(d.Notes[0], "when a new device joins") {
		t.Errorf("notes = %v, want one saying the schedule only approximates the event", d.Notes)
	}
}

func TestNewDraft_ATriggerWordIsNeverTrusted(t *testing.T) {
	// A manual trigger takes no value; one given is dropped, not saved.
	req := goodRequest()
	req.TriggerType, req.TriggerValue = "manual", "0 2 * * *"
	d, err := NewDraft(unattendedOffers(), okTrigger, req)
	if err != nil || d.Trigger.Value != "" {
		t.Errorf("draft = %+v, err = %v, want a manual trigger with no value", d, err)
	}
}
