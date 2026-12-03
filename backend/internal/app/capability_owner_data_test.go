package app

import (
	"testing"
	"time"

	"llm-proxy/internal/core/netaudit"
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

// A new device is what the network audit reports as new (unapproved and seen in its active window), with an address; newest first, three at
// most. Before the first look (no baseline) every device would read as new, so none is.
func TestNewDevices_FollowTheAuditsOwnTest(t *testing.T) {
	recent := panelNow.Add(-time.Hour)
	inv := models.DeviceInventory{Baselined: true, Devices: []models.NetworkDevice{
		{MAC: "a", IP: "192.168.50.31", Name: "Doorbell", FirstSeen: panelNow.Add(-26 * time.Hour), LastSeen: recent},
		{MAC: "b", IP: "192.168.50.23", FirstSeen: panelNow.Add(-2 * time.Hour), LastSeen: recent},
		{MAC: "c", IP: "192.168.50.9", FirstSeen: panelNow.Add(-time.Hour), LastSeen: recent, Approved: true},
		{MAC: "d", IP: "192.168.50.8", FirstSeen: panelNow.Add(-30 * 24 * time.Hour), LastSeen: panelNow.Add(-9 * 24 * time.Hour)},
		{MAC: "e", FirstSeen: panelNow.Add(-time.Hour), LastSeen: recent},
		{MAC: "f", IP: "192.168.50.7", FirstSeen: panelNow.Add(-20 * 24 * time.Hour), LastSeen: recent},
	}}
	got := newDevices(inv, panelNow)
	if len(got) != 3 || got[0].Address != "192.168.50.23" || got[1].Address != "192.168.50.31" || got[2].Address != "192.168.50.7" {
		t.Fatalf("new = %+v", got)
	}
	// The panel and the Devices card count the same devices.
	card := 0
	for _, d := range netaudit.ViewOf(inv, panelNow, nil).Devices {
		if d.New && d.IP != "" {
			card++
		}
	}
	if card != len(got) {
		t.Fatalf("the panel has %d new devices, the Devices card %d", len(got), card)
	}
	inv.Baselined = false
	if got := newDevices(inv, panelNow); len(got) != 0 {
		t.Fatalf("before a baseline nothing is new: %+v", got)
	}
}
