package netaudit

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"llm-proxy/models"
)

type memBaselines struct {
	data     map[string]models.ScanBaseline
	readErr  error
	writeErr error
}

func (m *memBaselines) key(ws, a string) string { return ws + "/" + a }
func (m *memBaselines) ReadBaseline(ws, a string) (models.ScanBaseline, error) {
	return m.data[m.key(ws, a)], m.readErr
}
func (m *memBaselines) WriteBaseline(ws, a string, b models.ScanBaseline) error {
	if m.writeErr != nil {
		return m.writeErr
	}
	m.data[m.key(ws, a)] = b
	return nil
}

func reporter(store *memBaselines, at time.Time) *RunReporter {
	r := NewRunReporter(store)
	r.now = func() time.Time { return at }
	return r
}

func scanned(findings ...Finding) context.Context {
	ctx, c := WithCollector(context.Background())
	c.Add(Result{Engine: "nmap", Hosts: hostsWith(findings...), Findings: findings})
	return ctx
}

func TestRunReporter_ARunWithoutScansGetsItsReportBackUntouched(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime)
	for _, ctx := range []context.Context{context.Background(), r.Begin(context.Background())} {
		if got := r.Augment(ctx, "ws", "nightly", "the model's report"); got != "the model's report" {
			t.Errorf("got %q", got)
		}
	}
	if len(store.data) != 0 {
		t.Error("a run that scanned nothing must not write a baseline")
	}
}

func TestRunReporter_ObservedComesFirstAndTheModelIsLabelled(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	got := reporter(store, reportTime).Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "all fine, nothing to worry about")
	observed, assessment, found := strings.Cut(got, AssessmentHeading)
	if !found || !strings.HasPrefix(observed, ObservedHeading) || !strings.Contains(assessment, "all fine, nothing to worry about") {
		t.Errorf("report:\n%s", got)
	}
	if strings.Contains(observed, "all fine") {
		t.Error("the model's words must not appear in the observed section")
	}
}

func TestRunReporter_SecondRunIsComparedWithTheFirst(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime)
	r.Augment(scanned(finding("10.0.0.1", 22, ""), finding("10.0.0.1", 80, "")), "ws", "nightly", "")

	r.now = func() time.Time { return reportTime.Add(24 * time.Hour) }
	got := r.Augment(scanned(finding("10.0.0.1", 22, ""), finding("10.0.0.1", 3306, "")), "ws", "nightly", "")
	if !strings.Contains(got, "1 new, 1 resolved, 0 changed, 1 unchanged") {
		t.Errorf("second run:\n%s", got)
	}
	b := store.data["ws/nightly"]
	if len(b.Findings) != 2 || !b.ScannedAt.Equal(reportTime.Add(24*time.Hour)) {
		t.Errorf("baseline = %+v (must be the latest scan only)", b)
	}
	if len(b.NewKeys) != 1 || b.NewKeys[0] != "10.0.0.1|tcp|3306|open_port" || len(b.Resolved) != 1 || b.Resolved[0].Port != 80 {
		t.Errorf("the baseline must remember what changed: new %v, resolved %+v", b.NewKeys, b.Resolved)
	}
}

func TestRunReporter_OnlyTheScanWithNothingBeforeItIsTheFirstScan(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime)
	r.Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	if !store.data["ws/nightly"].FirstScan {
		t.Error("the first scan is the baseline")
	}
	r.now = func() time.Time { return reportTime.Add(24 * time.Hour) }
	r.Augment(scanned(finding("10.0.0.1", 22, ""), finding("10.0.0.1", 80, "")), "ws", "nightly", "")
	if store.data["ws/nightly"].FirstScan {
		t.Error("a scan with an earlier one to compare against is not the first, even when everything in it is new")
	}
}

func TestRunReporter_AnAddressNotScannedThisTimeIsNotReportedResolved(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime)
	r.Augment(scanned(finding("10.0.0.1", 22, ""), finding("10.0.0.2", 445, "")), "ws", "nightly", "")

	// The second run only looks at 10.0.0.1.
	got := r.Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	if !strings.Contains(got, "0 new, 0 resolved") {
		t.Errorf("an address that was not scanned has not resolved:\n%s", got)
	}
	if len(store.data["ws/nightly"].Findings) != 2 {
		t.Errorf("the unscanned address's earlier findings must be carried forward: %+v", store.data["ws/nightly"])
	}
}

// fixedAcks hands the reporter one acceptance.
type fixedAcks struct{ acks []models.ScanAck }

func (a *fixedAcks) ReadAcks(string) ([]models.ScanAck, error)       { return a.acks, nil }
func (a *fixedAcks) WriteAcks(_ string, acks []models.ScanAck) error { a.acks = acks; return nil }

// The daily count behind the trend and the weekly summary is the same number the overview shows: accepted findings are not in it.
func TestRunReporter_TheDailyCountLeavesOutWhatTheOperatorAccepted(t *testing.T) {
	accepted, open := finding("10.0.0.1", 445, ""), finding("10.0.0.1", 80, "")
	spy := &auditSpy{}
	r := reporter(&memBaselines{data: map[string]models.ScanBaseline{}}, reportTime)
	r.hist = spy
	r.acks = &fixedAcks{acks: []models.ScanAck{{Key: accepted.Key(), AcceptedAt: reportTime.Add(-time.Hour), ExpiresAt: reportTime.Add(time.Hour), LastSeen: reportTime}}}
	r.Augment(scanned(accepted, open), "ws", "nightly", "")
	if len(spy.got) != 1 || len(spy.got[0]) != 1 || spy.got[0][0].Key() != open.Key() {
		t.Fatalf("recorded = %+v, want only the finding that is not accepted", spy.got)
	}
}

func TestRunReporter_StorageProblemsAreStatedNotHidden(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}, readErr: errors.New("corrupt"), writeErr: errors.New("disk full")}
	got := reporter(store, reportTime).Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	for _, want := range []string{"could not be read", "could not be saved"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
}

func TestRunReporter_AHostTheScanGaveUpOnKeepsItsEarlierFindingsAndIsFlagged(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime)
	r.Augment(scanned(finding("10.0.0.1", 22, ""), finding("10.0.0.2", 445, "")), "ws", "nightly", "")

	ctx, c := WithCollector(context.Background())
	c.Add(Result{Engine: "nmap", Hosts: []Host{
		{Addr: netip.MustParseAddr("10.0.0.1"), Up: true, Ports: []Port{{Number: 22, Proto: "tcp", State: "open"}}},
		{Addr: netip.MustParseAddr("10.0.0.2"), Up: true, Unscanned: true},
	}})
	got := r.Augment(ctx, "ws", "nightly", "")
	for _, want := range []string{"**not scanned to completion**", "10.0.0.2", "0 new, 0 resolved"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	if len(store.data["ws/nightly"].Findings) != 2 {
		t.Errorf("the abandoned host's earlier finding must be carried forward: %+v", store.data["ws/nightly"].Findings)
	}
}

func TestRunReporter_TheBaselineRecordsWhatChangedWhatWasUnscannedAndHowManyAnswered(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime)
	r.Augment(scanned(finding("10.0.0.1", 22, "9.6p1"), finding("10.0.0.2", 445, "")), "ws", "nightly", "")

	ctx, c := WithCollector(context.Background())
	c.Add(Result{Engine: "nmap", Hosts: []Host{
		{Addr: netip.MustParseAddr("10.0.0.1"), Up: true, Ports: []Port{{Number: 22, Proto: "tcp", State: "open", Version: "9.7p1"}}},
		{Addr: netip.MustParseAddr("10.0.0.2"), Up: true, Unscanned: true},
		{Addr: netip.MustParseAddr("10.0.0.3"), Up: false},
	}})
	r.Augment(ctx, "ws", "nightly", "")

	b := store.data["ws/nightly"]
	if was, ok := b.ChangedFrom[finding("10.0.0.1", 22, "").Key()]; !ok || was != "9.6p1" {
		t.Errorf("ChangedFrom = %v, want the ssh finding's earlier version", b.ChangedFrom)
	}
	if len(b.Unscanned) != 1 || b.Unscanned[0] != "10.0.0.2" {
		t.Errorf("Unscanned = %v", b.Unscanned)
	}
	if b.DevicesUp != 2 || !slices.Equal(b.UpAddrs, []string{"10.0.0.1", "10.0.0.2"}) {
		t.Errorf("DevicesUp = %d, UpAddrs = %v, want the two that answered, named", b.DevicesUp, b.UpAddrs)
	}
}

func TestRunReporter_ARescanOfOneDeviceKeepsWhatIsKnownAboutTheOthers(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime)
	ctx, c := WithCollector(context.Background())
	c.Add(Result{Engine: "nmap", Hosts: []Host{
		{Addr: netip.MustParseAddr("10.0.0.1"), Up: true, Ports: []Port{{Number: 22, Proto: "tcp", State: "open"}}},
		{Addr: netip.MustParseAddr("10.0.0.2"), Up: true, Ports: []Port{{Number: 445, Proto: "tcp", State: "open"}}},
		{Addr: netip.MustParseAddr("10.0.0.3"), Up: true, Unscanned: true},
	}, Findings: []Finding{finding("10.0.0.1", 22, ""), finding("10.0.0.2", 445, "")}})
	r.Augment(ctx, "ws", "nightly", "")

	rescan, rc := WithCollector(context.Background())
	rc.Add(Result{Engine: "nmap", Hosts: []Host{{Addr: netip.MustParseAddr("10.0.0.1"), Up: true}}})
	r.Augment(rescan, "ws", "nightly", "")

	b := store.data["ws/nightly"]
	if len(b.Unscanned) != 1 || b.Unscanned[0] != "10.0.0.3" {
		t.Errorf("a device this run did not look at stays flagged: Unscanned = %v", b.Unscanned)
	}
	if b.DevicesUp != 3 || !slices.Equal(b.UpAddrs, []string{"10.0.0.1", "10.0.0.2", "10.0.0.3"}) {
		t.Errorf("DevicesUp = %d, UpAddrs = %v, want 3 (the rescanned device, the one with findings, the flagged one)", b.DevicesUp, b.UpAddrs)
	}
}

type memAcks struct {
	acks     []models.ScanAck
	readErr  error
	writeErr error
	writes   int
}

func (m *memAcks) ReadAcks(string) ([]models.ScanAck, error) { return m.acks, m.readErr }
func (m *memAcks) WriteAcks(_ string, a []models.ScanAck) error {
	m.writes++
	if m.writeErr != nil {
		return m.writeErr
	}
	m.acks = a
	return nil
}

func TestRunReporter_AcceptedFindingsAreCountedNotListedAndStayInTheBaseline(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	ssh, telnet := finding("10.0.0.1", 22, "OpenSSH 9"), finding("10.0.0.1", 3306, "")
	ack, _ := NewAck(ssh, "jump host", 30, reportTime.Add(-time.Hour))
	acks := &memAcks{acks: []models.ScanAck{ack}}
	r := reporter(store, reportTime).WithAcks(acks)

	got := r.Augment(scanned(ssh, telnet), "ws", "nightly", "")
	if !strings.Contains(got, "1 finding(s) in this scan are accepted by the operator") {
		t.Errorf("the accepted count is stated:\n%s", got)
	}
	if strings.Contains(got, "22/tcp") || !strings.Contains(got, "3306/tcp") {
		t.Errorf("the accepted port must not be listed, the other must:\n%s", got)
	}
	if len(store.data["ws/nightly"].Findings) != 2 {
		t.Errorf("the baseline keeps every finding, accepted or not: %+v", store.data["ws/nightly"].Findings)
	}
	if acks.writes != 1 || !acks.acks[0].LastSeen.Equal(reportTime) {
		t.Errorf("a seen acceptance is refreshed and saved: %+v (writes %d)", acks.acks, acks.writes)
	}
}

func TestRunReporter_AChangedVersionOrAnExpiredAcceptanceComesBackIntoTheReport(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime)
	r.Augment(scanned(finding("10.0.0.1", 22, "OpenSSH 8")), "ws", "nightly", "") // the baseline

	ack, _ := NewAck(finding("10.0.0.1", 22, "OpenSSH 8"), "", 30, reportTime.Add(-time.Hour))
	r = reporter(store, reportTime.Add(24*time.Hour)).WithAcks(&memAcks{acks: []models.ScanAck{ack}})
	got := r.Augment(scanned(finding("10.0.0.1", 22, "OpenSSH 9")), "ws", "nightly", "")
	if !strings.Contains(got, "### Changed") || strings.Contains(got, "accepted by the operator") {
		t.Errorf("an upgrade after the acceptance is news again:\n%s", got)
	}

	expired, _ := NewAck(finding("10.0.0.1", 22, "OpenSSH 9"), "", 1, reportTime.Add(-72*time.Hour))
	r = reporter(&memBaselines{data: map[string]models.ScanBaseline{}}, reportTime).WithAcks(&memAcks{acks: []models.ScanAck{expired}})
	got = r.Augment(scanned(finding("10.0.0.1", 22, "OpenSSH 9")), "ws", "nightly", "")
	if !strings.Contains(got, "22/tcp") || strings.Contains(got, "accepted by the operator") {
		t.Errorf("an expired acceptance does not hide anything:\n%s", got)
	}
}

func TestRunReporter_AcknowledgementTroubleIsStatedAndNeverHidesFindings(t *testing.T) {
	f := finding("10.0.0.1", 22, "")
	got := reporter(&memBaselines{data: map[string]models.ScanBaseline{}}, reportTime).WithAcks(&memAcks{readErr: errors.New("corrupt")}).
		Augment(scanned(f), "ws", "nightly", "")
	if !strings.Contains(got, "could not be read, so every finding is listed") || !strings.Contains(got, "22/tcp") {
		t.Errorf("unreadable acceptances must not hide findings:\n%s", got)
	}
}

func TestRunReporter_TheSummaryIsSetAndHonoursAcceptedFindings(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	ssh, telnet := finding("10.0.0.1", 22, ""), finding("10.0.0.1", 3306, "")
	ack, _ := NewAck(ssh, "", 30, reportTime.Add(-time.Hour))
	r := reporter(store, reportTime).WithAcks(&memAcks{acks: []models.ScanAck{ack}})

	ctx := r.Begin(context.Background())
	if r.Summary(ctx) != "" {
		t.Error("no summary before a scan")
	}
	collector := CollectorFrom(ctx)
	collector.Add(Result{Engine: "nmap", Hosts: hostsWith(ssh, telnet), Findings: []Finding{ssh, telnet}})
	r.Augment(ctx, "ws", "nightly", "model text")
	got := r.Summary(ctx)
	if !strings.Contains(got, "1 accepted") || !strings.Contains(got, "first scan, 2 open port(s)") {
		t.Errorf("summary = %q", got)
	}
	if r.Summary(context.Background()) != "" {
		t.Error("a context without a collector has no summary")
	}
}

// smbHost is a device whose scan found SMBv1 (or, when fixed is true, only a current SMB version).
func smbHost(addr string, fixed bool) Host {
	out := "\n  dialects: \n    NT LM 0.12 (SMBv1) [dangerous, but default]\n    2.0.2\n    2.1\n    3.1.1"
	if fixed {
		out = "\n  dialects: \n    2.0.2\n    2.1\n    3.1.1"
	}
	return Host{Addr: netip.MustParseAddr(addr), Up: true, Ports: []Port{{Number: 445, Proto: "tcp", State: "open", Service: "microsoft-ds", Scripts: []Script{{ID: "smb-protocols", Output: out}}}}}
}

func scannedHosts(hosts ...Host) context.Context {
	ctx, c := WithCollector(context.Background())
	c.Add(Result{Engine: "nmap", Hosts: hosts})
	return ctx
}

func smbKey(addr string) string { return addr + "|tcp|445|" + CheckSMBv1 }

func TestRunReporter_AFindingMarkedFixedThatIsGoneIsConfirmedAndTheRecordRetired(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	fixes := &memFixes{records: []models.FixRecord{{Key: smbKey("10.0.0.1"), AppliedAt: reportTime.Add(-time.Hour)}, {Key: smbKey("10.0.0.2"), AppliedAt: reportTime.Add(-time.Hour)}}}
	reporter(store, reportTime.Add(-24*time.Hour)).Augment(scannedHosts(smbHost("10.0.0.1", false), smbHost("10.0.0.2", false)), "ws", "nightly", "")

	// The first device no longer shows SMBv1; the second still does.
	reporter(store, reportTime).WithFixes(fixes).Augment(scannedHosts(smbHost("10.0.0.1", true), smbHost("10.0.0.2", false)), "ws", "nightly", "")

	b := store.data["ws/nightly"]
	if len(b.FixedAt) != 1 || !b.FixedAt[smbKey("10.0.0.1")].Equal(reportTime.Add(-time.Hour)) {
		t.Errorf("the baseline should say the fixed finding is confirmed gone: %+v", b.FixedAt)
	}
	if len(fixes.records) != 1 || fixes.records[0].Key != smbKey("10.0.0.2") {
		t.Errorf("only the confirmed record is retired; the other finding is still there: %+v", fixes.records)
	}
}

func TestRunReporter_ARecordForADeviceNotScannedThisTimeStays(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	fixes := &memFixes{records: []models.FixRecord{{Key: smbKey("10.0.0.2"), AppliedAt: reportTime.Add(-time.Hour)}}}
	reporter(store, reportTime.Add(-24*time.Hour)).Augment(scannedHosts(smbHost("10.0.0.1", false), smbHost("10.0.0.2", false)), "ws", "nightly", "")

	reporter(store, reportTime).WithFixes(fixes).Augment(scannedHosts(smbHost("10.0.0.1", false)), "ws", "nightly", "")

	if len(fixes.records) != 1 || len(store.data["ws/nightly"].FixedAt) != 0 {
		t.Errorf("a device that was not looked at has not been fixed: records %+v, fixed %+v", fixes.records, store.data["ws/nightly"].FixedAt)
	}
}

func TestRunReporter_FixRecordsNeverChangeWhatTheReportListsOrCompares(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	fixes := &memFixes{records: []models.FixRecord{{Key: smbKey("10.0.0.1"), AppliedAt: reportTime.Add(-time.Hour)}}}
	got := reporter(store, reportTime).WithFixes(fixes).Augment(scannedHosts(smbHost("10.0.0.1", false)), "ws", "nightly", "")
	if !strings.Contains(got, "SMBv1") {
		t.Errorf("a finding marked fixed must still be reported while it is there:\n%s", got)
	}
	if fixes.writes != 0 || len(store.data["ws/nightly"].FixedAt) != 0 {
		t.Errorf("nothing was confirmed, so nothing is written: %d writes, %+v", fixes.writes, store.data["ws/nightly"].FixedAt)
	}
}

func TestRunReporter_FixRecordTroubleIsStatedAndNeverBreaksTheReport(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	reporter(store, reportTime.Add(-time.Hour)).Augment(scannedHosts(smbHost("10.0.0.1", false)), "ws", "nightly", "")
	fixes := &memFixes{readErr: errors.New("boom")}
	got := reporter(store, reportTime).WithFixes(fixes).Augment(scannedHosts(smbHost("10.0.0.1", true)), "ws", "nightly", "")
	if !strings.Contains(got, "fix records could not be read") {
		t.Errorf("the trouble is stated:\n%s", got)
	}
}

func (f *fakeExpectationStore) fail(err error) *fakeExpectationStore { f.err = err; return f }

func TestRunReporter_ADeviceThatDiffersFromItsExpectationIsReportedAndKept(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	exps := &fakeExpectationStore{items: []models.Expectation{expect("10.0.0.5", 631)}}
	r := reporter(store, reportTime).WithExpectations(exps)
	got := r.Augment(scannedHosts(hostOf("10.0.0.5", true, false, 22)), "ws", "nightly", "ok")
	for _, want := range []string{"Open port that is not expected", "Expected port not answering"} {
		if !strings.Contains(got, want) {
			t.Errorf("report is missing %q:\n%s", want, got)
		}
	}
	keys := keysOf(Diff(nil, store.data["ws/nightly"].Findings).New)
	if !slices.Contains(keys, "10.0.0.5|tcp|22|"+CheckUnexpectedPort) {
		t.Errorf("the finding is not in the baseline: %v", keys)
	}
}

func TestRunReporter_ExpectationTroubleIsStatedAndNeverHidesTheScan(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime).WithExpectations((&fakeExpectationStore{}).fail(errors.New("disk gone")))
	got := r.Augment(scannedHosts(hostOf("10.0.0.5", true, false, 22)), "ws", "nightly", "ok")
	if !strings.Contains(got, "could not be read") || !strings.Contains(got, "10.0.0.5") {
		t.Errorf("report:\n%s", got)
	}
}

type fakeLook struct {
	snap Snapshot
	err  error
}

func (f fakeLook) Refresh(context.Context) (Snapshot, error) { return f.snap, f.err }

func inventoryWith(devices ...models.NetworkDevice) models.DeviceInventory {
	return models.DeviceInventory{Baselined: true, Devices: devices}
}

func TestRunReporter_TheDeviceInventoryJoinsTheReportAndTheBaseline(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	snap := Snapshot{Inventory: inventoryWith(models.NetworkDevice{MAC: macTV, IP: "10.0.0.5", FirstSeen: reportTime, LastSeen: reportTime}),
		Current: []Neighbor{nb("10.0.0.5", macTV)}}
	r := reporter(store, reportTime).WithInventory(fakeLook{snap: snap})
	got := r.Augment(scannedHosts(hostOf("10.0.0.5", true, false, 22)), "ws", "nightly", "ok")
	if !strings.Contains(got, "New device on the network") {
		t.Errorf("the new device is in the report:\n%s", got)
	}
	if keys := keysOf(Diff(nil, store.data["ws/nightly"].Findings).New); !slices.Contains(keys, "10.0.0.5||0|"+CheckNewDevice) {
		t.Errorf("the finding is kept in the baseline: %v", keys)
	}
}

func TestRunReporter_InventoryFindingsOfDevicesThisScanDidNotLookAtAreLeftOut(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	snap := Snapshot{Inventory: inventoryWith(
		models.NetworkDevice{MAC: macTV, IP: "10.0.0.5", FirstSeen: reportTime, LastSeen: reportTime},
		models.NetworkDevice{MAC: macOther, IP: "10.0.0.6", FirstSeen: reportTime, LastSeen: reportTime})}
	// A rescan of one device must not report every other new device as new.
	r := reporter(store, reportTime).WithInventory(fakeLook{snap: snap})
	r.Augment(scannedHosts(hostOf("10.0.0.5", true, false, 22)), "ws", "nightly", "ok")
	for _, f := range store.data["ws/nightly"].Findings {
		if f.Check == CheckNewDevice && f.Device != "10.0.0.5" {
			t.Errorf("a finding for a device this scan did not look at: %+v", f)
		}
	}
}

func TestRunReporter_ASilentDeviceIsReportedFromTheNeighbourTable(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	snap := Snapshot{Inventory: inventoryWith(), Current: []Neighbor{nb("10.0.0.7", macTV)}}
	r := reporter(store, reportTime).WithInventory(fakeLook{snap: snap})
	got := r.Augment(scannedHosts(Host{Addr: netip.MustParseAddr("10.0.0.7")}), "ws", "nightly", "ok")
	if !strings.Contains(got, "Device that answers but stays silent") {
		t.Errorf("report:\n%s", got)
	}
}

func TestRunReporter_NotBeingAbleToLookIsStatedNeverReadAsClean(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime).WithInventory(fakeLook{err: errors.New("no table")})
	got := r.Augment(scannedHosts(hostOf("10.0.0.5", true, false, 22)), "ws", "nightly", "ok")
	if !strings.Contains(got, "could not be checked") || !strings.Contains(got, "10.0.0.5") {
		t.Errorf("the trouble is stated and the scan is still reported:\n%s", got)
	}
}

type fakeTracker struct {
	findings []Finding
	err      error
}

func (f fakeTracker) Track(context.Context, []Host) ([]Finding, error) { return f.findings, f.err }

func TestRunReporter_AChangedIdentityJoinsTheReportAndIsKept(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	changed := Finding{Device: "10.0.0.5", Port: 22, Proto: "tcp", Check: CheckHostKeyChanged, Severity: SeverityMedium, Evidence: "changed"}
	r := reporter(store, reportTime).WithIdentities(fakeTracker{findings: []Finding{changed, {Device: "10.0.0.99", Port: 22, Proto: "tcp", Check: CheckHostKeyChanged}}})
	got := r.Augment(scannedHosts(hostOf("10.0.0.5", true, false, 22)), "ws", "nightly", "ok")
	if !strings.Contains(got, "SSH host key") && !strings.Contains(got, "host key") {
		t.Errorf("report:\n%s", got)
	}
	for _, f := range store.data["ws/nightly"].Findings {
		if f.Device == "10.0.0.99" {
			t.Errorf("a finding for a device this scan did not look at: %+v", f)
		}
	}
	if keys := keysOf(Diff(nil, store.data["ws/nightly"].Findings).New); !slices.Contains(keys, "10.0.0.5|tcp|22|"+CheckHostKeyChanged) {
		t.Errorf("not kept: %v", keys)
	}
}

func TestRunReporter_IdentityTroubleIsStatedAndNeverHidesTheScan(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime).WithIdentities(fakeTracker{err: errors.New("disk gone")})
	got := r.Augment(scannedHosts(hostOf("10.0.0.5", true, false, 22)), "ws", "nightly", "ok")
	if !strings.Contains(got, "could not be checked") || !strings.Contains(got, "10.0.0.5") {
		t.Errorf("report:\n%s", got)
	}
}

type fakeHostLooker struct {
	look HostLook
	err  error
}

func (f fakeHostLooker) Look(context.Context) (HostLook, error) { return f.look, f.err }

var listenerOn8080 = Finding{Device: HostDevice, Port: 8080, Proto: "tcp", Check: CheckNewListener, Severity: SeverityMedium}

func TestRunReporter_HostFindingsAreKeptThoughTheComputerIsNotAScannedDevice(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime).WithHost(fakeHostLooker{look: HostLook{Findings: []Finding{listenerOn8080}}})
	got := r.Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	if !strings.Contains(got, "8080") {
		t.Errorf("the host finding must be in the report:\n%s", got)
	}
	b := store.data["ws/nightly"]
	if !slices.ContainsFunc(b.Findings, func(f Finding) bool { return f.Key() == listenerOn8080.Key() }) {
		t.Fatalf("baseline lacks the host finding: %+v", b.Findings)
	}
	if b.DevicesUp != 1 {
		t.Errorf("DevicesUp = %d: the computer itself is not a device that answered", b.DevicesUp)
	}
}

func TestRunReporter_AHostFindingThatWentAwayIsResolvedNotCarriedForever(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime).WithHost(fakeHostLooker{look: HostLook{Findings: []Finding{listenerOn8080}}})
	r.Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")

	r = reporter(store, reportTime.Add(24*time.Hour)).WithHost(fakeHostLooker{})
	r.Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	b := store.data["ws/nightly"]
	if slices.ContainsFunc(b.Findings, func(f Finding) bool { return f.Device == HostDevice }) {
		t.Errorf("a closed port must leave the baseline: %+v", b.Findings)
	}
	if len(b.Resolved) != 1 || b.Resolved[0].Key() != listenerOn8080.Key() {
		t.Errorf("Resolved = %+v", b.Resolved)
	}
}

func TestRunReporter_AHostWatchThatCouldNotLookKeepsEarlierFindingsAndSaysSo(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	reporter(store, reportTime).WithHost(fakeHostLooker{look: HostLook{Findings: []Finding{listenerOn8080}}}).
		Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")

	r := reporter(store, reportTime.Add(24*time.Hour)).WithHost(fakeHostLooker{err: errors.New("no /proc")})
	got := r.Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	if !strings.Contains(got, "this computer could not be checked") {
		t.Errorf("the report must say the host was not checked:\n%s", got)
	}
	if !slices.ContainsFunc(store.data["ws/nightly"].Findings, func(f Finding) bool { return f.Key() == listenerOn8080.Key() }) {
		t.Error("a look that failed says nothing about whether the port closed: the earlier finding stands")
	}
}

func TestRunReporter_SaysHowManyWatchedPlacesItCouldNotRead(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime).WithHost(fakeHostLooker{look: HostLook{Unreadable: 3}})
	got := r.Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	if !strings.Contains(got, "3 watched locations") {
		t.Errorf("report:\n%s", got)
	}
}

func TestRunReporter_SaysThePortsWereNotCheckedOnAComputerThatCannotListThem(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	got := reporter(store, reportTime).WithHost(fakeHostLooker{look: HostLook{PortsUnchecked: true}}).Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	if !strings.Contains(got, "open ports were not checked") || !strings.Contains(got, "startup files were compared") {
		t.Errorf("a computer whose ports were not listed must never read as a quiet one:\n%s", got)
	}
	quiet := reporter(store, reportTime).WithHost(fakeHostLooker{look: HostLook{}}).Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	if strings.Contains(quiet, "ports were not checked") {
		t.Errorf("the note must appear only when the ports were not listed:\n%s", quiet)
	}
}

func TestRunReporter_NamesWhereTheUnreadablePlacesAreAndWhy(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	look := HostLook{Unreadable: 3, UnreadableWhere: "/usr/lib/modules (2), /usr/bin (1)", UnreadableWhy: "permission denied"}
	got := reporter(store, reportTime).WithHost(fakeHostLooker{look: look}).Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	for _, want := range []string{"3 watched locations", "/usr/lib/modules (2), /usr/bin (1)", "permission denied"} {
		if !strings.Contains(got, want) {
			t.Errorf("report missing %q:\n%s", want, got)
		}
	}
}

func TestPrivilegeNotes_SayEachUnfinishedPartAndTheStartingPoint(t *testing.T) {
	if got := privilegeNotes(HostLook{}); got != "" {
		t.Errorf("a full look with nothing learned says nothing, got %q", got)
	}
	got := privilegeNotes(HostLook{ModulesUnread: true, SetIDIncomplete: true, PrivilegeLearned: true})
	for _, want := range []string{"kernel modules could not be read", "did not finish", "starting point"} {
		if !strings.Contains(got, want) {
			t.Errorf("notes %q lack %q", got, want)
		}
	}
}

func TestRunReporter_TheReportListsExposedServicesAndKeepsWhatTheOperatorAccepted(t *testing.T) {
	ssh := Host{Addr: netip.MustParseAddr("10.0.0.1"), Up: true, Ports: []Port{
		{Number: 22, Proto: "tcp", State: "open", Service: "ssh", Product: "OpenSSH", Version: "9.6p1"},
		{Number: 21, Proto: "tcp", State: "open", Service: "ftp"},
	}}
	got := reporter(&memBaselines{data: map[string]models.ScanBaseline{}}, reportTime).Augment(scannedHosts(ssh), "ws", "nightly", "")
	if !strings.Contains(got, "### Exposed services worth reviewing") || !strings.Contains(got, "| 10.0.0.1 | 22/tcp | ssh | OpenSSH 9.6p1 | Remote administration |") || !strings.Contains(got, "| 10.0.0.1 | 21/tcp | ftp |") {
		t.Errorf("the report lists the services:\n%s", got)
	}

	ack, _ := NewAck(Finding{Device: "10.0.0.1", Port: 22, Proto: "tcp", Check: CheckOpenPort, Service: "ssh", Version: "OpenSSH 9.6p1"}, "jump host", 30, reportTime.Add(-time.Hour))
	got = reporter(&memBaselines{data: map[string]models.ScanBaseline{}}, reportTime).WithAcks(&memAcks{acks: []models.ScanAck{ack}}).Augment(scannedHosts(ssh), "ws", "nightly", "")
	if strings.Contains(got, "22/tcp | ssh") || !strings.Contains(got, "| 10.0.0.1 | 21/tcp | ftp |") {
		t.Errorf("an accepted port is not listed, the other still is:\n%s", got)
	}
}

func TestRunReporter_AnAuditLeavesItsTypedRecordForTheRunFolder(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	r := reporter(store, reportTime)
	ctx, c := WithCollector(context.Background())
	c.Add(Result{Engine: "nmap", Hosts: []Host{{Addr: netip.MustParseAddr("10.0.0.1"), Up: true, Ports: []Port{{Number: 22, Proto: "tcp", State: "open"}}}}, Findings: []Finding{finding("10.0.0.1", 22, "")}})
	r.Augment(ctx, "ws", "nightly", "1. Look at the ssh port.")

	files := r.Files(ctx)
	if len(files) != 1 || files[0].Name != RecordFileName {
		t.Fatalf("files = %+v", files)
	}
	for _, want := range []string{`"audit": "nightly"`, `"up": 1`, `"assessment": "1. Look at the ssh port."`} {
		if !strings.Contains(files[0].Content, want) {
			t.Errorf("record lacks %s:\n%s", want, files[0].Content)
		}
	}
	if none := r.Files(context.Background()); len(none) != 0 {
		t.Errorf("a run that is not collecting has no record: %+v", none)
	}
}
