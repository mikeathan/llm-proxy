package nextsteps

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/models"
)

// fakeModel answers with a fixed reply and keeps what it was asked.
type fakeModel struct {
	reply  string
	err    error
	asked  string
	called int
}

func (f *fakeModel) Complete(_ context.Context, _, user string) (string, error) {
	f.called++
	f.asked = user
	return f.reply, f.err
}

var allTools = []string{models.ToolNetworkScan, models.ToolNetworkFindings, models.ToolAuditStart, models.ToolHostCheck,
	models.ToolAgentSecrets, models.ToolDraftSetup, models.ToolFileRead}

// discoverRun is a chat discover scan of a block with three devices.
func discoverRun() Run {
	var r Run
	r.Offered = allTools
	r.Add(models.ToolNetworkScan, models.StepFacts{
		Devices: []models.StepDevice{
			{Address: "192.168.1.1", Standing: models.StandingKnown},
			{Address: "192.168.1.125", Standing: models.StandingNew, Class: "printer"},
			{Address: "192.168.1.140", Standing: models.StandingUnlisted},
		},
		Scan: &models.StepScan{Mode: "discover", Scope: "192.168.1.0/24"},
	})
	return r
}

func TestPick_AsksOnlyAfterACapabilityTool(t *testing.T) {
	m := &fakeModel{reply: `{"steps":[{"action":"host_check"}]}`}
	r := Run{Offered: allTools}
	r.Add(models.ToolFileRead, models.StepFacts{})
	steps, err := Pick(context.Background(), m, Input{Message: "read notes.md", Run: r})
	if err != nil || steps != nil || m.called != 0 {
		t.Fatalf("a chat with no capability tool must ask nothing: steps=%v err=%v calls=%d", steps, err, m.called)
	}
}

func TestPick_ShowsTheModelFactsAndFittingActionsOnly(t *testing.T) {
	m := &fakeModel{reply: `{"steps":[]}`}
	if _, err := Pick(context.Background(), m, Input{Message: "Scan my network for devices", Run: discoverRun()}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"The owner asked: Scan my network for devices",
		"Tools that ran: network_scan",
		"devices: 192.168.1.1 (known); 192.168.1.125 (new, printer); 192.168.1.140 (unlisted)",
		"last scan: discover of 192.168.1.0/24",
		"scan_services(address): ", "scan_checks(address): ", "scan_all_services: ", "scan_nightly: ", "host_check: ",
	} {
		if !strings.Contains(m.asked, want) {
			t.Errorf("question lacks %q:\n%s", want, m.asked)
		}
	}
	// No port and no check was found, so nothing may be explained; nothing the chat was not offered is listed.
	for _, absent := range []string{"explain_port", "explain_check", "host_check_daily"} {
		if strings.Contains(m.asked, absent) {
			t.Errorf("question offers %s without its facts:\n%s", absent, m.asked)
		}
	}
}

func TestPick_NotOfferedToolsGiveNoActions(t *testing.T) {
	m := &fakeModel{reply: `{"steps":[]}`}
	r := discoverRun()
	r.Offered = []string{models.ToolNetworkScan} // no draft_setup, no host_check
	if _, err := Pick(context.Background(), m, Input{Run: r}); err != nil {
		t.Fatal(err)
	}
	for _, absent := range []string{"scan_nightly", "host_check", "audit_start"} {
		if strings.Contains(m.asked, absent) {
			t.Errorf("%s is listed though its tool was not offered", absent)
		}
	}
}

func TestPick_BoundsWhatTheModelIsShown(t *testing.T) {
	var r Run
	r.Offered = allTools
	f := models.StepFacts{}
	for i := range 50 {
		addr := "10.0.0." + strings.Repeat("1", 1) + string(rune('0'+i%10)) + string(rune('0'+i/10))
		f.Devices = append(f.Devices, models.StepDevice{Address: addr, Standing: models.StandingNew})
	}
	r.Add(models.ToolNetworkScan, f)
	m := &fakeModel{reply: `{"steps":[]}`}
	if _, err := Pick(context.Background(), m, Input{Message: strings.Repeat("x", 2000), Run: r}); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(m.asked, "(new)"); n != maxDevices {
		t.Errorf("devices shown = %d, want %d", n, maxDevices)
	}
	if strings.Contains(m.asked, strings.Repeat("x", maxMessage+1)) {
		t.Error("the owner's message is not cut")
	}
}

func TestPick_ModelFailureIsAnError(t *testing.T) {
	m := &fakeModel{err: errors.New("down")}
	if _, err := Pick(context.Background(), m, Input{Run: discoverRun()}); err == nil {
		t.Fatal("want an error when the model fails")
	}
}

func TestRunAdd_KeepsEachToolOnceAndTheLatestScan(t *testing.T) {
	var r Run
	r.Add(models.ToolNetworkScan, models.StepFacts{Scan: &models.StepScan{Mode: "discover", Scope: "10.0.0.0/24"}})
	r.Add(models.ToolNetworkScan, models.StepFacts{Scan: &models.StepScan{Mode: "services", Scope: "10.0.0.5", ServicesRead: true}})
	if len(r.Ran) != 1 || r.Facts.Scan.Scope != "10.0.0.5" {
		t.Fatalf("ran=%v scan=%+v", r.Ran, r.Facts.Scan)
	}
	if !r.Wanted() {
		t.Error("a scan is a capability tool")
	}
}
