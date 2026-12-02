package nextsteps

import (
	"testing"

	"llm-proxy/models"
)

func TestActionTable_IDsAreUniqueAndEveryRowIsComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range actionTable {
		if seen[a.id] {
			t.Errorf("action %s is listed twice", a.id)
		}
		seen[a.id] = true
		if a.about == "" || a.label == nil || a.prompt == nil {
			t.Errorf("action %s is missing words", a.id)
		}
		if a.rerun && len(a.tools) == 0 {
			t.Errorf("action %s reruns no tool", a.id)
		}
		if len(a.topics) == 0 {
			t.Errorf("action %s has no topic, so it is never offered", a.id)
		}
		if a.rerun && len(toolTopics[a.tools[0]]) == 0 {
			t.Errorf("action %s reruns %s, which is not a capability tool", a.id, a.tools[0])
		}
	}
}

func TestScanAllServices_OnlyAfterAShallowScanOfSeveralDevices(t *testing.T) {
	r := discoverRun()
	if !actionByID(t, "scan_all_services").fits(r) {
		t.Error("a discover scan of three devices should offer a services scan of them all")
	}
	r.Facts.Scan = &models.StepScan{Mode: "services", Scope: "192.168.1.0/24", ServicesRead: true}
	if actionByID(t, "scan_all_services").fits(r) {
		t.Error("a services scan already read services")
	}
}

func TestSignature(t *testing.T) {
	if got := actionByID(t, "explain_port").signature(); got != "explain_port(address, port)" {
		t.Errorf("signature = %q", got)
	}
	if got := actionByID(t, "audit_start").signature(); got != "audit_start" {
		t.Errorf("signature = %q", got)
	}
}

func actionByID(t *testing.T, id string) action {
	t.Helper()
	for _, a := range actionTable {
		if a.id == id {
			return a
		}
	}
	t.Fatalf("no action %s", id)
	return action{}
}
