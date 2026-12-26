package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"llm-proxy/internal/core/netaudit"
	"llm-proxy/models"
)

type fakeSeries struct {
	asked int
	days  []models.NetworkDay
	err   error
}

func (f *fakeSeries) Series(n int) ([]models.NetworkDay, error) { f.asked = n; return f.days, f.err }

type fakeBaselines struct {
	b    models.ScanBaseline
	read [2]string
	err  error
}

func (f *fakeBaselines) ReadBaseline(ws, a string) (models.ScanBaseline, error) {
	f.read = [2]string{ws, a}
	return f.b, f.err
}

func overviewHandlers(devices *fakeDevices, series *fakeSeries, b *fakeBaselines) *NetauditOverviewHandlers {
	return NewNetauditOverviewHandlers(devices, &fakePresence{}, series, b)
}

func getOverview(h *NetauditOverviewHandlers, query string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.Get(rec, httptest.NewRequest(http.MethodGet, "/admin/api/netaudit/overview"+query, nil))
	return rec
}

func TestOverviewHandler_JoinsTheInventoryTheLastAuditAndTheSeries(t *testing.T) {
	now := time.Now()
	devices := &fakeDevices{inv: models.DeviceInventory{Baselined: true, Devices: []models.NetworkDevice{{MAC: "aa:bb:cc:00:00:01", IP: "192.168.1.1", Name: "Router", Approved: true, FirstSeen: now.AddDate(0, -2, 0), LastSeen: now}}}}
	series := &fakeSeries{days: []models.NetworkDay{{Date: "2026-10-31", Devices: 1}}}
	bases := &fakeBaselines{b: models.ScanBaseline{ScannedAt: now, Findings: []models.ScanFinding{{Severity: netaudit.SeverityHigh}}}}
	rec := getOverview(overviewHandlers(devices, series, bases), "?workspace_id=ws&automation=nightly&days=30")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var got netaudit.Overview
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Posture != netaudit.PostureAttention || got.Findings.Serious != 1 || got.Devices.Known != 1 || len(got.Series) != 1 {
		t.Errorf("overview = %+v", got)
	}
	if bases.read != [2]string{"ws", "nightly"} || series.asked != 30 {
		t.Errorf("read %v, asked %d days", bases.read, series.asked)
	}
}

func TestOverviewHandler_WithoutAnAuditItStillShowsTheNetwork(t *testing.T) {
	bases := &fakeBaselines{err: errors.New("must not be read")}
	rec := getOverview(overviewHandlers(&fakeDevices{}, &fakeSeries{}, bases), "")
	if rec.Code != http.StatusOK || bases.read != [2]string{} {
		t.Errorf("status %d, baseline read %v", rec.Code, bases.read)
	}
}

func TestOverviewHandler_NamesTheMonitorsThatHaveStopped(t *testing.T) {
	since := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	h := overviewHandlers(&fakeDevices{}, &fakeSeries{}, &fakeBaselines{}).WithMonitors(func() []netaudit.MonitorStall {
		return []netaudit.MonitorStall{{ID: netaudit.MonitorDNS, Words: "the DNS comparison", Since: since}}
	})
	var got netaudit.Overview
	if err := json.Unmarshal(getOverview(h, "").Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Stopped) != 1 || got.Stopped[0].Words != "the DNS comparison" || !got.Stopped[0].Since.Equal(since) {
		t.Errorf("stopped = %+v", got.Stopped)
	}
}

func TestOverviewHandler_TheDaysAreBoundedAndMustBeANumber(t *testing.T) {
	series := &fakeSeries{}
	h := overviewHandlers(&fakeDevices{}, series, &fakeBaselines{})
	if rec := getOverview(h, "?days=100000"); rec.Code != http.StatusOK || series.asked != maxOverviewDays {
		t.Errorf("status %d, asked %d days", rec.Code, series.asked)
	}
	if rec := getOverview(h, "?days=abc"); rec.Code != http.StatusBadRequest {
		t.Errorf("a non-numeric days must be refused, got %d", rec.Code)
	}
}

func TestOverviewHandler_AReadFailureIsAServerError(t *testing.T) {
	if rec := getOverview(overviewHandlers(&fakeDevices{err: errors.New("disk")}, &fakeSeries{}, &fakeBaselines{}), ""); rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d", rec.Code)
	}
}

type fakeTouches2 struct{ list []models.DecoyTouch }

func (f fakeTouches2) Read() ([]models.DecoyTouch, error) { return f.list, nil }

func TestOverviewHandler_ListsAttackPathsWhileTheModuleIsOn(t *testing.T) {
	now := time.Now()
	devices := &fakeDevices{inv: models.DeviceInventory{Baselined: true, Gateway: "192.168.1.1"}}
	bases := &fakeBaselines{b: models.ScanBaseline{ScannedAt: now, Findings: []models.ScanFinding{{Device: netaudit.HostDevice, Check: netaudit.CheckHostSSHPasswordLogin, Severity: netaudit.SeverityLow}}}}
	on := true
	h := overviewHandlers(devices, &fakeSeries{}, bases).WithAttackPaths(func() bool { return on }, fakeTouches2{list: []models.DecoyTouch{{Source: "192.168.1.77", Port: 2222, Count: 1}}})
	read := func() netaudit.Overview {
		var got netaudit.Overview
		if err := json.Unmarshal(getOverview(h, "?workspace_id=ws&automation=nightly").Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := read()
	if len(got.AttackPaths) != 1 || !got.AttackPaths[0].Entry.Probing {
		t.Fatalf("paths = %+v, want one, entered by a device that touched a decoy", got.AttackPaths)
	}
	on = false
	if got := read(); len(got.AttackPaths) != 0 {
		t.Fatalf("paths = %+v while the module is off", got.AttackPaths)
	}
}
