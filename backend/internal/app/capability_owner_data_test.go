package app

import (
	"testing"
	"time"

	"llm-proxy/internal/platform/persistence"
	"llm-proxy/models"
)

var panelNow = time.Date(2026, 12, 3, 14, 0, 0, 0, time.UTC)

// Only an automation whose latest run failed lately is worth a look; one that failed and then ran clean, or failed long ago, is not.
func TestFailedRuns_LatestRunFailedLately(t *testing.T) {
	runs := map[string]persistence.RunOutcome{
		"nightly-scan": {Timestamp: panelNow.Add(-12 * time.Hour), Error: "model did not answer"},
		"weather":      {Timestamp: panelNow.Add(-2 * time.Hour), Error: "boom"},
		"fine":         {Timestamp: panelNow.Add(-time.Hour)},
		"old":          {Timestamp: panelNow.Add(-8 * 24 * time.Hour), Error: "boom"},
	}
	got := failedRuns(runs, panelNow)
	if len(got) != 2 || got[0].Automation != "weather" || got[1].Automation != "nightly-scan" {
		t.Fatalf("failed = %+v", got)
	}
	if failedRuns(nil, panelNow) != nil {
		t.Fatal("no state, no runs")
	}
}

// A new device is one not approved, first seen in the last week, with an address; newest first, three at most. Before the first look
// (no baseline) every device would read as new, so none is.
func TestNewDevices_UnapprovedAndRecent(t *testing.T) {
	inv := models.DeviceInventory{Baselined: true, Devices: []models.NetworkDevice{
		{MAC: "a", IP: "192.168.50.31", Name: "Doorbell", FirstSeen: panelNow.Add(-26 * time.Hour)},
		{MAC: "b", IP: "192.168.50.23", FirstSeen: panelNow.Add(-2 * time.Hour)},
		{MAC: "c", IP: "192.168.50.9", FirstSeen: panelNow.Add(-time.Hour), Approved: true},
		{MAC: "d", IP: "192.168.50.8", FirstSeen: panelNow.Add(-9 * 24 * time.Hour)},
		{MAC: "e", FirstSeen: panelNow.Add(-time.Hour)},
		{MAC: "f", IP: "192.168.50.7", FirstSeen: panelNow.Add(-3 * time.Hour)},
		{MAC: "g", IP: "192.168.50.6", FirstSeen: panelNow.Add(-4 * time.Hour)},
	}}
	got := newDevices(inv, panelNow)
	if len(got) != 3 || got[0].Address != "192.168.50.23" || got[1].Address != "192.168.50.7" || got[2].Address != "192.168.50.6" {
		t.Fatalf("new = %+v", got)
	}
	inv.Baselined = false
	if got := newDevices(inv, panelNow); len(got) != 0 {
		t.Fatalf("before a baseline nothing is new: %+v", got)
	}
}
