package scantool

import (
	"context"
	"net/netip"
	"slices"
	"testing"

	"llm-proxy/internal/core/netaudit"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/models"
)

func TestFactsOf_DevicesPortsAndTheScanInCanonicalForm(t *testing.T) {
	view := scanView{
		Hosts: []viewHost{
			{Addr: "10.0.0.5", Device: deviceNew, Kind: "printer", Ports: []viewPort{{Port: 80}, {Port: 631}}},
			{Addr: "10.0.0.6", Device: deviceKnown},
			{Addr: "10.0.0.7", Unscanned: true},
		},
		Findings: []netaudit.Finding{{Device: "10.0.0.6", Port: 23, Check: "telnet"}, {Device: "a router", Port: 22}},
	}
	f := factsOf(netaudit.ModePorts, []string{" 10.0.0.9/24", "10.0.1.1"}, view)
	wantDevices := []models.StepDevice{{Address: "10.0.0.5", Standing: models.StandingNew, Class: "printer"}, {Address: "10.0.0.6", Standing: models.StandingKnown}}
	if !slices.Equal(f.Devices, wantDevices) {
		t.Errorf("devices = %+v (an unscanned device has no facts)", f.Devices)
	}
	wantPorts := []models.StepPort{{Address: "10.0.0.5", Port: 80}, {Address: "10.0.0.5", Port: 631}, {Address: "10.0.0.6", Port: 23}}
	if !slices.Equal(f.Ports, wantPorts) {
		t.Errorf("ports = %+v (a finding whose device is not an address gives none)", f.Ports)
	}
	if f.Scan == nil || *f.Scan != (models.StepScan{Mode: "ports", Scope: "10.0.0.0/24, 10.0.1.1"}) {
		t.Errorf("scan = %+v", f.Scan)
	}
	if s := factsOf(netaudit.ModeServices, []string{"10.0.0.5"}, scanView{}).Scan; s == nil || !s.ServicesRead {
		t.Errorf("a services scan read services: %+v", s)
	}
}

func TestFactsOf_ATargetThatIsNotAnAddressGivesNoScan(t *testing.T) {
	if f := factsOf(netaudit.ModeDiscover, []string{"10.0.0.5", "printer; rm -rf"}, scanView{}); f.Scan != nil {
		t.Errorf("scan = %+v, want none", f.Scan)
	}
}

func TestWithFacts_OnlyAnAttendedChatScanCarriesFacts(t *testing.T) {
	facts := models.StepFacts{Devices: []models.StepDevice{{Address: "10.0.0.5"}}}
	if _, ok := withFacts(context.Background(), "text", facts).(models.FactsResult); !ok {
		t.Error("an attended chat scan carries its facts")
	}
	if got := withFacts(models.WithUnattendedRun(context.Background()), "text", facts); got != "text" {
		t.Errorf("an unattended run gets the plain text, got %T", got)
	}
	if got := withFacts(models.WithScanSettings(context.Background(), models.ScanSettings{}), "text", facts); got != "text" {
		t.Errorf("an audit gets the plain text, got %T", got)
	}
}

// The app always wires a digest (an ordinary chat gets "" from it): the scan still carries its facts through the registry.
func TestTool_AChatScanCarriesFactsWithTheAppsDigestWired(t *testing.T) {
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
	res, ok := out.(models.FactsResult)
	if !ok {
		t.Fatalf("result is %T, want models.FactsResult", out)
	}
	if len(res.Facts.Devices) != 2 || res.Facts.Devices[1].Standing != models.StandingUnlisted || res.Facts.Scan == nil {
		t.Errorf("facts = %+v", res.Facts)
	}
}
