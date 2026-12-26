package netaudit

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"llm-proxy/models"
)

const (
	listKeys     = "\n  Supported authentication methods: \n    publickey"
	listPassword = "\n  Supported authentication methods: \n    publickey\n    password"
)

func TestSSHLoginStateNeedsAList(t *testing.T) {
	cases := map[string]models.SSHLoginState{
		listKeys:                            models.SSHLoginKeysOnly,
		listPassword:                        models.SSHLoginPasswords,
		"Failed to connect to ssh server":   "",
		"publickey":                         "",
		"Supported authentication methods:": "",
	}
	for out, want := range cases {
		if got, ok := sshLoginState(out); got != want || ok != (want != "") {
			t.Errorf("sshLoginState(%q) = %q %v, want %q", out, got, ok, want)
		}
	}
}

type fakeSSHScanner struct {
	output string
	asked  int
}

func (f *fakeSSHScanner) SSHLoginScan(_ context.Context, device string, ports []int) (Result, error) {
	f.asked++
	return Result{Hosts: []Host{{Addr: netip.MustParseAddr(device), Up: true, Ports: []Port{{
		Number: ports[0], Proto: "tcp", State: "open", Scripts: []Script{{ID: SSHAuthScript, Output: f.output}},
	}}}}}, nil
}

type memSSHStore struct{ list []models.SSHLogin }

func (m *memSSHStore) Read() ([]models.SSHLogin, error) { return m.list, nil }
func (m *memSSHStore) Write(l []models.SSHLogin) error  { m.list = l; return nil }

func sshHost(service string, guessed bool) []Host {
	return []Host{{Addr: netip.MustParseAddr("192.168.1.5"), Up: true, Ports: []Port{{Number: 23, Proto: "tcp", State: "open", Service: service, Guessed: guessed}}}}
}

func TestSSHLoginsAsksOnceADayAndKeepsTheLastAnswer(t *testing.T) {
	scanner, store := &fakeSSHScanner{output: listPassword}, &memSSHStore{}
	now := time.Date(2026, 12, 26, 2, 0, 0, 0, time.UTC)
	s := NewSSHLogins(scanner, store, func() bool { return true })
	s.now = func() time.Time { return now }
	check := func() int {
		silent, err := s.Check(t.Context(), sshHost("ssh", false), nil)
		if err != nil {
			t.Fatal(err)
		}
		return len(silent)
	}
	check()
	now = now.Add(time.Hour)
	check() // a rescan the same day asks nothing
	if scanner.asked != 1 {
		t.Fatalf("asked %d times, want 1", scanner.asked)
	}
	now = now.Add(24 * time.Hour)
	scanner.output = "Failed to connect to ssh server"
	if failed := check(); failed != 1 || scanner.asked != 2 {
		t.Fatalf("failed=%d asked=%d", failed, scanner.asked)
	}
	known, err := s.Known(nil)
	if err != nil || len(known) != 1 || known[0].State != models.SSHLoginPasswords {
		t.Errorf("a failed attempt must keep the last answer: %+v %v", known, err)
	}
}

func TestSSHLoginsLeavesAlone(t *testing.T) {
	cases := map[string]struct {
		enabled bool
		hosts   []Host
		skip    map[string]bool
	}{
		"switched off":    {false, sshHost("ssh", false), nil},
		"left out":        {true, sshHost("ssh", false), map[string]bool{"192.168.1.5": true}},
		"guessed by port": {true, sshHost("ssh", true), nil},
		"not ssh":         {true, sshHost("telnet", false), nil},
	}
	for name, tc := range cases {
		scanner := &fakeSSHScanner{output: listKeys}
		if _, err := NewSSHLogins(scanner, &memSSHStore{}, func() bool { return tc.enabled }).Check(t.Context(), tc.hosts, tc.skip); err != nil || scanner.asked != 0 {
			t.Errorf("%s: asked %d, %v", name, scanner.asked, err)
		}
	}
}

func TestSSHLoginNewerKeysOnlyClearsAnOldDeepResult(t *testing.T) {
	old := time.Date(2026, 10, 29, 0, 0, 0, 0, time.UTC)
	deep := []models.DeepCheck{{Device: "192.168.1.5", At: old, Findings: []models.ScanFinding{{Device: "192.168.1.5", Port: 22, Check: CheckSSHPasswordLogin}}}}
	known := newestLogins(nil, deep)
	if f, ok := sshLoginFinding(known[0]); !ok || f.Evidence != "The SSH server accepts password login (from the deep check of 2026-10-29)" {
		t.Fatalf("deep alone = %+v %v", f, ok)
	}
	known = newestLogins([]models.SSHLogin{{Device: "192.168.1.5", Port: 22, State: models.SSHLoginKeysOnly, CheckedAt: old.AddDate(0, 1, 0)}}, deep)
	if _, ok := sshLoginFinding(known[0]); ok || len(known) != 1 {
		t.Errorf("a newer keys-only answer must clear it: %+v", known)
	}
}

func TestSupersededByNewerSSHLogin(t *testing.T) {
	at := time.Date(2026, 10, 29, 0, 0, 0, 0, time.UTC)
	check := models.DeepCheck{Device: "192.168.1.5", At: at, Findings: []models.ScanFinding{{Device: "192.168.1.5", Port: 22, Check: CheckSSHPasswordLogin}, {Device: "192.168.1.5", Port: 443, Check: CheckSelfSigned}}}
	login := func(state models.SSHLoginState, checked time.Time) []models.SSHLogin {
		return []models.SSHLogin{{Device: "192.168.1.5", Port: 22, State: state, CheckedAt: checked, AttemptedAt: checked}}
	}
	cases := map[string]struct {
		logins []models.SSHLogin
		left   int
	}{
		"newer keys only":   {login(models.SSHLoginKeysOnly, at.Add(time.Hour)), 1},
		"older keys only":   {login(models.SSHLoginKeysOnly, at.Add(-time.Hour)), 2},
		"newer passwords":   {login(models.SSHLoginPasswords, at.Add(time.Hour)), 2},
		"no answer is kept": {[]models.SSHLogin{{Device: "192.168.1.5", Port: 22, AttemptedAt: at.Add(time.Hour)}}, 2},
	}
	for name, tc := range cases {
		got := SupersededSSHLogin(check, tc.logins)
		if len(got.Findings) != tc.left || (len(got.Warnings) > 0) != (tc.left == 1) {
			t.Errorf("%s: %+v warnings %v", name, got.Findings, got.Warnings)
		}
	}
	if len(check.Findings) != 2 {
		t.Error("the stored check must not change")
	}
}

type blockedSSHScanner struct{ entered, release chan struct{} }

func (b *blockedSSHScanner) SSHLoginScan(context.Context, string, []int) (Result, error) {
	b.entered <- struct{}{}
	<-b.release
	return Result{}, nil
}

// The pages read the answers while a run is asking a slow device, and a deep check finishing meanwhile keeps its answer.
func TestSSHLoginsReadableAndWritableWhileARunIsAsking(t *testing.T) {
	scanner := &blockedSSHScanner{entered: make(chan struct{}), release: make(chan struct{})}
	s := NewSSHLogins(scanner, &memSSHStore{}, func() bool { return true })
	done := make(chan error)
	go func() {
		_, err := s.Check(t.Context(), sshHost("ssh", false), nil)
		done <- err
	}()
	<-scanner.entered
	other := models.DeepCheck{Device: "192.168.1.9", At: time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC), Ports: []models.DeepPortResult{{Port: 22, Login: models.SSHLoginKeysOnly}}}
	read := make(chan int)
	go func() {
		if err := s.Note(other); err != nil {
			t.Error(err)
		}
		all, _ := s.All()
		read <- len(all)
	}()
	select {
	case n := <-read:
		if n != 2 {
			t.Errorf("records during the run = %d", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reading waits for the run")
	}
	close(scanner.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if all, _ := s.All(); len(all) != 2 {
		t.Errorf("the run dropped a newer answer: %+v", all)
	}
}
