package netaudit

import (
	"context"
	"net/netip"
	"strings"
	"testing"
	"time"

	"llm-proxy/models"
)

// downScan is a run that found one address not answering.
func downScan(addr string) context.Context {
	ctx, c := WithCollector(context.Background())
	c.Add(Result{Engine: "nmap", Hosts: []Host{{Addr: netip.MustParseAddr(addr), Up: false}}})
	return ctx
}

// A device that is switched off was not checked: its findings are kept and said to be unchecked, they are not "resolved", a fix is not
// confirmed by its silence, and they are not "new" when it wakes.
func TestRunReporter_ADeviceThatDoesNotAnswerIsNotCheckedNotFixed(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime)
	night := func(n int) { r.now = func() time.Time { return reportTime.Add(time.Duration(n) * 24 * time.Hour) } }
	r.Augment(scanned(finding("10.0.0.2", 445, "")), "ws", "nightly", "")

	night(1)
	got := r.Augment(downScan("10.0.0.2"), "ws", "nightly", "")
	for _, want := range []string{"0 new, 0 resolved", "0 up, 1 down", "1 device with earlier findings did not answer"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	b := store.data["ws/nightly"]
	if len(b.Findings) != 1 || !b.Away["10.0.0.2"].Equal(reportTime.Add(24*time.Hour)) || b.DevicesUp != 0 {
		t.Fatalf("baseline = %+v, want the finding kept and the device away since the first missed night", b)
	}

	night(2)
	got = r.Augment(scanned(finding("10.0.0.2", 445, "")), "ws", "nightly", "")
	if !strings.Contains(got, "0 new, 0 resolved, 0 changed, 1 unchanged") || len(store.data["ws/nightly"].Away) != 0 {
		t.Errorf("a device that woke up shows nothing new:\n%s", got)
	}

	night(3)
	r.Augment(downScan("10.0.0.2"), "ws", "nightly", "")
	night(3 + awayDays)
	got = r.Augment(downScan("10.0.0.2"), "ws", "nightly", "")
	if !strings.Contains(got, "0 new, 1 resolved") || len(store.data["ws/nightly"].Findings) != 0 {
		t.Errorf("after %d days without an answer the findings are dropped:\n%s", awayDays, got)
	}
}

// A finding read from a record of our own (a decoy touch) does not depend on the device answering, so its absence is an answer.
func TestRunReporter_ARecordsFindingIsNotKeptForADeviceThatIsAway(t *testing.T) {
	touch := finding("10.0.0.2", 2222, "")
	touch.Check, touch.Severity = CheckDecoyTouched, SeverityHigh
	store := &memBaselines{data: map[string]models.ScanBaseline{"ws/nightly": {ScannedAt: reportTime.Add(-24 * time.Hour), Findings: []Finding{touch}}}}
	if got := reporter(store, reportTime).Augment(downScan("10.0.0.2"), "ws", "nightly", ""); !strings.Contains(got, "1 resolved") {
		t.Errorf("report:\n%s", got)
	}
}
