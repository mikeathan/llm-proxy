package netaudit

import (
	"fmt"
	"slices"
	"time"

	"llm-proxy/models"
)

// A device that did not answer the scan was not checked. Its earlier findings are kept, so a computer that is switched off at night is
// not "fixed" in the evening and "new" in the morning, and a fix is never confirmed by silence (ADR-0189). After awayDays without an
// answer they are dropped: by then they say nothing useful about the network.
const (
	awayDays  = 14
	awayLimit = awayDays * 24 * time.Hour
)

// recordChecks are findings with a port that are read from a record (the decoys' touches, the router's list, an outside service) and
// not from the device's own answer: for these, not being there any more is an answer, whether or not the device is on.
var recordChecks = []string{CheckDecoyTouched, CheckUPnPForward, CheckInternetExposedPort}

// awayDevices are the devices of the last scan that did not answer this one: the findings kept for them, and since when each has been
// away.
type awayDevices struct {
	kept  []Finding
	since map[string]time.Time
}

// keepAway finds what to keep for the devices that did not answer. current is what this run already has, which always wins.
func keepAway(prev models.ScanBaseline, hosts []Host, current []Finding, at time.Time) awayDevices {
	out := awayDevices{since: map[string]time.Time{}}
	silent := map[string]bool{}
	for _, h := range hosts {
		if !h.Up && !h.Unscanned {
			silent[h.Addr.String()] = true
		}
	}
	have := byKey(current)
	for _, f := range prev.Findings {
		if _, dup := have[f.Key()]; dup || f.Port == 0 || !silent[f.Device] || slices.Contains(recordChecks, f.Check) {
			continue
		}
		since, known := prev.Away[f.Device]
		if !known {
			since = at
		}
		if at.Sub(since) >= awayLimit {
			continue
		}
		out.kept = append(out.kept, f)
		out.since[f.Device] = since
	}
	return out
}

// note says in the report that these findings were not checked, or "" when every device answered.
func (a awayDevices) note() string {
	if len(a.since) == 0 {
		return ""
	}
	return fmt.Sprintf("\n\n> Note: %s with earlier findings did not answer, so %s could not be checked. They stay listed until the device answers, or for %d days.",
		plural(len(a.since), "device", "devices"), plural(len(a.kept), "finding", "findings"), awayDays)
}

// answeredOrGone leaves out the findings of devices that did not answer: their absence confirms no fix.
func answeredOrGone(findings []Finding, hosts []Host) []Finding {
	silent := map[string]bool{}
	for _, h := range hosts {
		if !h.Up {
			silent[h.Addr.String()] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(findings), func(f Finding) bool {
		return f.Port != 0 && silent[f.Device] && !slices.Contains(recordChecks, f.Check)
	})
}
