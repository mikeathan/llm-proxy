package scantool

import (
	"context"
	"net/netip"
	"strings"
	"testing"

	"llm-proxy/internal/core/netaudit"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/models"
)

// textOf is the text the model reads of a tool result, with or without next steps for the owner.
func textOf(t *testing.T, out any) string {
	t.Helper()
	switch v := out.(type) {
	case string:
		return v
	case models.StepsResult:
		return v.Text
	}
	t.Fatalf("unexpected result type %T", out)
	return ""
}

func labels(steps []models.NextStep) []string {
	out := make([]string, len(steps))
	for i, s := range steps {
		out[i] = s.Label
	}
	return out
}

func TestNextSteps_ADiscoverScanOffersACloserLookAServicesScanAndTheNightlyScan(t *testing.T) {
	view := scanView{Hosts: []viewHost{{Addr: "192.168.50.1", Device: deviceKnown}, {Addr: "192.168.50.60", Device: deviceUnlisted}, {Addr: "192.168.50.61", Device: deviceNew}}}
	steps := nextSteps(netaudit.ModeDiscover, []string{"192.168.50.0/24"}, view)
	want := []models.NextStep{
		{Label: "Look closer at 192.168.50.60", Prompt: "Scan 192.168.50.60 for services and versions."},
		{Label: "Scan every device for services", Prompt: "Scan 192.168.50.0/24 for services and versions."},
		{Label: "Run this scan every night", Prompt: "Set up an automation that runs this discover scan of 192.168.50.0/24 every night."},
	}
	if len(steps) != len(want) {
		t.Fatalf("steps = %v", labels(steps))
	}
	for i := range want {
		if steps[i] != want[i] {
			t.Errorf("step %d = %+v, want %+v", i, steps[i], want[i])
		}
	}
}

func TestNextSteps_AServicesScanExplainsAFindingAndNeverOffersAnotherServicesScan(t *testing.T) {
	view := scanView{
		Hosts:    []viewHost{{Addr: "10.0.0.5", Device: deviceNew}, {Addr: "10.0.0.6", Device: deviceKnown}},
		Findings: []netaudit.Finding{{Device: "10.0.0.5", Port: 23, Check: "telnet"}},
	}
	got := labels(nextSteps(netaudit.ModeServices, []string{"10.0.0.0/24"}, view))
	if strings.Join(got, "|") != "Explain 10.0.0.5 port 23|Run this scan every night" {
		t.Errorf("steps = %v", got)
	}
}

func TestNextSteps_ATargetThatIsNotAnAddressIsNeverRepeated(t *testing.T) {
	view := scanView{Hosts: []viewHost{{Addr: "10.0.0.5", Device: deviceNew}, {Addr: "10.0.0.6"}}}
	got := labels(nextSteps(netaudit.ModeDiscover, []string{"10.0.0.5", "printer; rm -rf"}, view))
	if strings.Join(got, "|") != "Look closer at 10.0.0.5" {
		t.Errorf("steps = %v", got)
	}
}

func TestNextSteps_TargetsAreWrittenBackCanonical(t *testing.T) {
	got := nextSteps(netaudit.ModePorts, []string{" 10.0.0.9/24", "10.0.1.1"}, scanView{})
	if len(got) != 1 || got[0].Prompt != "Set up an automation that runs this ports scan of 10.0.0.0/24, 10.0.1.1 every night." {
		t.Errorf("steps = %+v", got)
	}
}

func TestWithSteps_OnlyAnAttendedChatScanCarriesSteps(t *testing.T) {
	steps := []models.NextStep{{Label: "a", Prompt: "b"}}
	if _, ok := withSteps(context.Background(), "text", steps).(models.StepsResult); !ok {
		t.Error("an attended chat scan carries its steps")
	}
	if got := withSteps(models.WithUnattendedRun(context.Background()), "text", steps); got != "text" {
		t.Errorf("an unattended run gets the plain text, got %T", got)
	}
	if got := withSteps(context.Background(), "text", nil); got != "text" {
		t.Errorf("no steps gives the plain text, got %T", got)
	}
}

func TestViewOf_AnAddressTheInventoryDoesNotHoldIsUnlisted(t *testing.T) {
	res := netaudit.Result{Hosts: []netaudit.Host{{Addr: netip.MustParseAddr("10.0.0.5"), Up: true}, {Addr: netip.MustParseAddr("10.0.0.6"), Up: true}}}
	v := viewOf(res, map[string]netaudit.DeviceFact{"10.0.0.5": {Known: true}})
	if v.Hosts[0].Device != deviceKnown || v.Hosts[1].Device != deviceUnlisted {
		t.Errorf("devices = %q, %q", v.Hosts[0].Device, v.Hosts[1].Device)
	}
	if v := viewOf(res, nil); v.Hosts[1].Device != "" {
		t.Errorf("with no inventory nothing is said about a device, got %q", v.Hosts[1].Device)
	}
}

// The app always wires a digest (an ordinary chat gets "" from it): the scan still offers its steps through the registry.
func TestTool_AChatScanOffersStepsWithTheAppsDigestWired(t *testing.T) {
	hosts := []netaudit.Host{{Addr: netip.MustParseAddr("10.0.0.5"), Up: true}, {Addr: netip.MustParseAddr("10.0.0.6"), Up: true}}
	digest := func(context.Context, *netaudit.CurrentScan, int) string { return "" }
	facts := func(context.Context, []netaudit.Host) map[string]netaudit.DeviceFact {
		return map[string]netaudit.DeviceFact{"10.0.0.5": {Known: true}}
	}
	r := toolregistry.NewLocalToolRegistry(nil, nil, nil, nil, nil, nil).Use(Module(Deps{Scanner: &fakeScanner{res: netaudit.Result{Engine: "portprobe", Hosts: hosts}}, Digest: digest, Facts: facts}))
	out, err := r.ExecuteTool(context.Background(), proxy.ToolCall{Function: proxy.FunctionCall{Name: models.ToolNetworkScan, Arguments: `{"targets":["10.0.0.0/24"],"mode":"discover"}`}})
	if err != nil {
		t.Fatal(err)
	}
	res, ok := out.(models.StepsResult)
	if !ok {
		t.Fatalf("result is %T, want models.StepsResult", out)
	}
	if got := strings.Join(labels(res.Steps), "|"); got != "Look closer at 10.0.0.6|Scan every device for services|Run this scan every night" {
		t.Errorf("steps = %s", got)
	}
}
