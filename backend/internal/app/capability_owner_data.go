package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/core/netaudit"
	"llm-proxy/internal/core/netaudit/findingsview"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/models"
)

// The owner's own data on the capability panel (ADR-0101), read on the panel's request from stores already kept: each automation's latest
// run time and error from the workspace's state.json (LastRunOutcomes, which skips the event logs), the device inventory and the latest
// audit's findings. Nothing is polled and no model is
// asked. A store that cannot be read leaves its part out rather than failing the panel.

// recentWindow is how far back a failed run is worth a look; maxNewDevices caps the devices carried.
const (
	recentWindow  = 7 * 24 * time.Hour
	maxNewDevices = 3
	maxFailedRuns = 3
)

func (s *AppServices) addOwnerData(ctx context.Context, id string, facts *capabilities.Facts) {
	facts.Now = time.Now()
	if store := s.Persistence(); store != nil {
		if runs, err := store.LastRunOutcomes(id); err == nil {
			facts.FailedRuns = failedRuns(runs, facts.Now)
		}
	}
	if s.netaudit == nil {
		return
	}
	if inv := s.netaudit.Inventory; inv != nil {
		if view, err := inv.View(); err == nil {
			facts.NewDevices = newDevices(view, facts.Now)
		}
	}
	if audits := s.auditNames(id); len(audits) > 0 && ctx.Err() == nil {
		if rep, ok, err := findingsview.Latest(s.findingsReader(), id, audits); err == nil && ok {
			at, _ := time.Parse(time.RFC3339, rep.ScannedAt)
			facts.Findings = &capabilities.Findings{At: at, New: rep.NewOpen()}
		}
	}
}

// failedRuns are the automations whose latest run failed within the window, newest first.
func failedRuns(runs map[string]persistence.RunOutcome, now time.Time) []capabilities.Run {
	var out []capabilities.Run
	for name, run := range runs {
		if run.Error != "" && now.Sub(run.Timestamp) <= recentWindow {
			out = append(out, capabilities.Run{Automation: name, At: run.Timestamp, FollowUp: strings.HasPrefix(name, followUpRunPrefix)})
		}
	}
	slices.SortFunc(out, func(a, b capabilities.Run) int { return b.At.Compare(a.At) })
	return out[:min(len(out), maxFailedRuns)]
}

// newDevices are the devices the network audit reports as new (netaudit.NewDeviceIsNews, the test behind the new-device finding), with an
// IPv4 address, newest first. Before the first look every device would be new, so none is.
func newDevices(inv models.DeviceInventory, now time.Time) []capabilities.Device {
	if !inv.Baselined {
		return nil
	}
	var out []capabilities.Device
	for _, d := range inv.Devices {
		if d.IP != "" && netaudit.NewDeviceIsNews(d, now) {
			out = append(out, capabilities.Device{Address: d.IP, Name: d.Name, Seen: d.FirstSeen})
		}
	}
	slices.SortFunc(out, func(a, b capabilities.Device) int { return b.Seen.Compare(a.Seen) })
	return out[:min(len(out), maxNewDevices)]
}
