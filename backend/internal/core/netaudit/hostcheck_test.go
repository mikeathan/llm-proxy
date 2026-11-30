package netaudit

import (
	"errors"
	"reflect"
	"testing"

	"llm-proxy/internal/platform/hostwatch"
)

// A quick check is read-only and never learns: on a computer that has no first look it must say so, not report a quiet one.
func TestHostCheck_WithoutAFirstLookItSaysSoAndWritesNothing(t *testing.T) {
	src := &fakeHost{listeners: []hostwatch.Listener{ssh}, files: []hostwatch.FileState{{ID: "sudoers", Hash: "aa"}}}
	store := &memHostStore{}
	look, err := newWatcher(src, store).Check(t.Context())
	if !errors.Is(err, ErrNoHostBaseline) {
		t.Fatalf("err = %v, want ErrNoHostBaseline", err)
	}
	if len(look.Findings) != 0 || store.writes != 0 || !store.w.ListenersAt.IsZero() {
		t.Errorf("nothing may be learned or reported: findings %+v, writes %d, stored %+v", look.Findings, store.writes, store.w)
	}
}

func TestHostCheck_ReportsWhatChangedWithoutTouchingTheBaselineOrThePackagePass(t *testing.T) {
	src := &fakeHost{listeners: []hostwatch.Listener{ssh}, files: []hostwatch.FileState{{ID: "sudoers", Hash: "aa"}}}
	store := &memHostStore{}
	w := newWatcher(src, store)
	if _, err := w.Look(t.Context()); err != nil {
		t.Fatal(err)
	}
	before, writes := store.w, store.writes
	src.integrityRan = false
	src.listeners = []hostwatch.Listener{ssh, {Proto: "tcp", Port: 8080}}
	src.files = []hostwatch.FileState{{ID: "sudoers", Hash: "bb"}}

	look, err := w.Check(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var port, file bool
	for _, f := range look.Findings {
		port = port || (f.Check == CheckNewListener && f.Port == 8080)
		file = file || f.Check == HostFileCheck("sudoers")
	}
	if !port || !file {
		t.Errorf("a new port and a changed startup file must both be reported: %+v", look.Findings)
	}
	if src.integrityRan || !look.IntegritySkipped {
		t.Errorf("the slow package pass must not run, and the look must say it was not done (ran %v, skipped %v)", src.integrityRan, look.IntegritySkipped)
	}
	if store.writes != writes || !reflect.DeepEqual(store.w, before) {
		t.Errorf("a check must not write the baseline: writes %d -> %d", writes, store.writes)
	}
}

// A list the audit never learned must not be learned in memory and then described as recorded.
func TestHostCheck_NeverClaimsToHaveRecordedAStartingPoint(t *testing.T) {
	src := &fakeHost{listeners: []hostwatch.Listener{ssh}, files: []hostwatch.FileState{{ID: "sudoers", Hash: "aa"}}}
	store := &memHostStore{}
	w := newWatcher(src, store)
	if _, err := w.Look(t.Context()); err != nil {
		t.Fatal(err)
	}
	src.privilege = hostwatch.Privilege{Checked: true, ModulesRead: true, SetIDComplete: true, LoginAccounts: []string{"root"}}
	writes := store.writes
	look, err := w.Check(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !look.PrivilegeNoStart {
		t.Error("lists with no starting point must be flagged so the answer says they were not compared")
	}
	if look.PrivilegeLearned || store.writes != writes || store.w.Privilege.AccountsSeen {
		t.Errorf("a check learned something: learned %v, writes %d, stored %+v", look.PrivilegeLearned, store.writes-writes, store.w.Privilege)
	}
}

// A baseline whose ports were never listed must not make a check pretend the ports were compared.
func TestHostCheck_PortsWithoutAStartingPointAreSaidToBeUnchecked(t *testing.T) {
	src := &fakeHost{lerr: hostwatch.ErrUnavailable, files: []hostwatch.FileState{{ID: "sudoers", Hash: "aa"}}}
	store := &memHostStore{}
	w := newWatcher(src, store)
	if _, err := w.Look(t.Context()); err != nil {
		t.Fatal(err)
	}
	src.lerr, src.listeners = nil, []hostwatch.Listener{ssh}
	look, err := w.Check(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !look.PortsUnchecked || len(look.Findings) != 0 {
		t.Errorf("ports with no starting point are unchecked, not quiet: %+v", look)
	}
}

func TestHostCheck_AnUnreadablePortListIsAnErrorNotAQuietComputer(t *testing.T) {
	src := &fakeHost{listeners: []hostwatch.Listener{ssh}, files: []hostwatch.FileState{{ID: "sudoers", Hash: "aa"}}}
	w := newWatcher(src, &memHostStore{})
	if _, err := w.Look(t.Context()); err != nil {
		t.Fatal(err)
	}
	src.lerr = errors.New("boom")
	if _, err := w.Check(t.Context()); err == nil {
		t.Fatal("want an error")
	}
}
