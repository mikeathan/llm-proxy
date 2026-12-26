package netaudit

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"llm-proxy/models"
)

// The nightly SSH login check (Constitution II.3, ADR-0194): while the operator has switched it on, an audit asks each SSH port it
// found which login methods it allows. It is a sign-in with a made-up name that sends no password; the server logs it, and a
// tool that bans after failed sign-ins counts it once, so a device is asked at most once a day whatever starts the audit.

const (
	// sshAttemptGap is the least time between two attempts at one device, answered or not. It is under a day so a nightly run at the
	// same hour is never skipped for being a few minutes early.
	sshAttemptGap = 20 * time.Hour
	// sshScanBudget bounds one device and sshRunBudget a whole run.
	sshScanBudget = 90 * time.Second
	sshRunBudget  = 10 * time.Minute
	sshService    = "ssh"
	maxSSHLogins  = 512
)

// SSHLoginScanner asks one device's SSH ports: *Service.
type SSHLoginScanner interface {
	SSHLoginScan(ctx context.Context, device string, ports []int) (Result, error)
}

// SSHLoginStore keeps the answers and the attempts.
type SSHLoginStore interface {
	Read() ([]models.SSHLogin, error)
	Write([]models.SSHLogin) error
}

// SSHLogins holds what is known about how each SSH server lets people sign in, and asks them when the switch is on.
type SSHLogins struct {
	scanner SSHLoginScanner
	store   SSHLoginStore
	enabled func() bool
	now     func() time.Time
	// run keeps one check at a time, so two runs cannot both find a device due. mu guards each read-and-write of the store and is
	// never held while a device is asked, so the pages can read while a run is going.
	run sync.Mutex
	mu  sync.Mutex
}

func NewSSHLogins(scanner SSHLoginScanner, store SSHLoginStore, enabled func() bool) *SSHLogins {
	return &SSHLogins{scanner: scanner, store: store, enabled: enabled, now: time.Now}
}

type sshPort struct {
	device string
	port   int
}

// Known is the newest answer for each SSH port, from the nightly check's store and from the deep checks given.
func (s *SSHLogins) Known(deep []models.DeepCheck) ([]models.SSHLogin, error) {
	var stored []models.SSHLogin
	if s != nil {
		var err error
		if stored, err = s.All(); err != nil {
			return nil, err
		}
	}
	return newestLogins(stored, deep), nil
}

func newestLogins(stored []models.SSHLogin, deep []models.DeepCheck) []models.SSHLogin {
	at := map[sshPort]models.SSHLogin{}
	keep := func(l models.SSHLogin) {
		k := sshPort{l.Device, l.Port}
		if l.State != "" && !l.CheckedAt.Before(at[k].CheckedAt) {
			at[k] = l
		}
	}
	for _, c := range deep {
		for _, p := range c.Ports {
			keep(models.SSHLogin{Device: c.Device, Port: p.Port, State: p.Login, CheckedAt: c.At})
		}
		// A deep check stored before it recorded the state says it only through its finding.
		for _, f := range c.Findings {
			if f.Check == CheckSSHPasswordLogin {
				keep(models.SSHLogin{Device: f.Device, Port: f.Port, State: models.SSHLoginPasswords, CheckedAt: c.At})
			}
		}
	}
	for _, l := range stored {
		keep(l)
	}
	out := make([]models.SSHLogin, 0, len(at))
	for _, l := range at {
		out = append(out, l)
	}
	slices.SortFunc(out, compareLogins)
	return out
}

func compareLogins(a, b models.SSHLogin) int {
	if a.Device != b.Device {
		return compareDevices(a.Device, b.Device)
	}
	return a.Port - b.Port
}

func compareDevices(a, b string) int {
	x, errX := netip.ParseAddr(a)
	y, errY := netip.ParseAddr(b)
	if errX != nil || errY != nil {
		return 0
	}
	return x.Compare(y)
}

// Note records what a deep check found, so the device shows it. It is not an attempt of the nightly check.
func (s *SSHLogins) Note(check models.DeepCheck) error {
	if !slices.ContainsFunc(check.Ports, func(p models.DeepPortResult) bool { return p.Login != "" }) {
		return nil
	}
	return s.update(func(stored []models.SSHLogin) []models.SSHLogin {
		for _, p := range check.Ports {
			if p.Login != "" {
				stored = upsertLogin(stored, check.Device, p.Port, func(l *models.SSHLogin) { l.State, l.CheckedAt, l.Nightly = p.Login, check.At, false })
			}
		}
		return stored
	})
}

// update reads the store, changes it and writes it as one step.
func (s *SSHLogins) update(change func([]models.SSHLogin) []models.SSHLogin) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.store.Read()
	if err != nil {
		return err
	}
	return s.store.Write(change(stored))
}

// All is every stored answer, for the device list.
func (s *SSHLogins) All() ([]models.SSHLogin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.Read()
}

// Check asks the SSH ports of the scanned hosts that are due, unless the switch is off. skip holds addresses the operator left out.
// The attempt is saved before the device is asked, so a run that dies cannot ask it again. It returns the devices that gave no
// answer.
func (s *SSHLogins) Check(ctx context.Context, hosts []Host, skip map[string]bool) (silent []string, err error) {
	if s == nil || !s.enabled() {
		return nil, nil
	}
	s.run.Lock()
	defer s.run.Unlock()
	ctx, cancel := context.WithTimeout(ctx, sshRunBudget)
	defer cancel()
	for _, h := range hosts {
		device, ports := h.Addr.String(), sshPorts(h)
		if ctx.Err() != nil || len(ports) == 0 || skip[device] {
			continue
		}
		answered, err := s.checkDevice(ctx, device, ports)
		if err != nil {
			return silent, err
		}
		if !answered {
			silent = append(silent, device)
		}
	}
	return silent, nil
}

// checkDevice saves the attempt, asks the device and saves what it answered. A device asked within sshAttemptGap is left alone and
// counts as answered, so it is not reported as silent.
func (s *SSHLogins) checkDevice(ctx context.Context, device string, ports []int) (bool, error) {
	now := s.now()
	due := false
	err := s.update(func(stored []models.SSHLogin) []models.SSHLogin {
		if due = !attemptedSince(stored, device, now.Add(-sshAttemptGap)); due {
			for _, p := range ports {
				stored = upsertLogin(stored, device, p, func(l *models.SSHLogin) { l.AttemptedAt = now })
			}
		}
		return stored
	})
	if err != nil {
		return false, fmt.Errorf("failed to save the SSH login results: %w", err)
	}
	if !due {
		return true, nil
	}
	answers := s.ask(ctx, device, ports)
	if len(answers) == 0 {
		return false, nil
	}
	err = s.update(func(stored []models.SSHLogin) []models.SSHLogin {
		for port, state := range answers {
			stored = upsertLogin(stored, device, port, func(l *models.SSHLogin) { l.State, l.CheckedAt, l.Nightly = state, now, true })
		}
		return stored
	})
	if err != nil {
		return true, fmt.Errorf("failed to save the SSH login results: %w", err)
	}
	return true, nil
}

func (s *SSHLogins) ask(ctx context.Context, device string, ports []int) map[int]models.SSHLoginState {
	ctx, cancel := context.WithTimeout(ctx, sshScanBudget)
	defer cancel()
	res, err := s.scanner.SSHLoginScan(ctx, device, ports)
	if err != nil {
		return nil
	}
	out := map[int]models.SSHLoginState{}
	for _, h := range res.Hosts {
		for _, p := range h.Ports {
			for _, sc := range p.Scripts {
				if state, ok := sshLoginState(sc.Output); ok && sc.ID == SSHAuthScript && h.Addr.String() == device {
					out[p.Number] = state
				}
			}
		}
	}
	return out
}

// sshPorts are the host's open ports that answered as SSH. A service only guessed from the port number is left alone.
func sshPorts(h Host) []int {
	if !h.Up || h.Unscanned {
		return nil
	}
	var out []int
	for _, p := range h.Ports {
		if p.State == "open" && p.Proto == "tcp" && p.Service == sshService && !p.Guessed {
			out = append(out, p.Number)
		}
	}
	return out[:min(len(out), MaxDeepPorts)]
}

func attemptedSince(stored []models.SSHLogin, device string, since time.Time) bool {
	return slices.ContainsFunc(stored, func(l models.SSHLogin) bool { return l.Device == device && l.AttemptedAt.After(since) })
}

// upsertLogin changes the port's record, adding it first when there is none. The list keeps the most recently attempted.
func upsertLogin(list []models.SSHLogin, device string, port int, change func(*models.SSHLogin)) []models.SSHLogin {
	i := slices.IndexFunc(list, func(l models.SSHLogin) bool { return l.Device == device && l.Port == port })
	if i < 0 {
		if len(list) >= maxSSHLogins {
			oldest := slices.MinFunc(list, func(a, b models.SSHLogin) int { return a.AttemptedAt.Compare(b.AttemptedAt) })
			list = slices.DeleteFunc(list, func(l models.SSHLogin) bool { return l == oldest })
		}
		list = append(list, models.SSHLogin{Device: device, Port: port})
		i = len(list) - 1
	}
	change(&list[i])
	return list
}

// sshLoginFinding is the finding for a port that accepts a password, dated, or false for one that takes keys only.
func sshLoginFinding(l models.SSHLogin) (Finding, bool) {
	evidence := sshLoginEvidence(l.State)
	if evidence == "" {
		return Finding{}, false
	}
	source := "from the deep check of "
	if l.Nightly {
		source = "checked by the nightly audit on "
	}
	return Finding{
		Device: l.Device, Port: l.Port, Proto: "tcp", Service: sshService, Check: CheckSSHPasswordLogin,
		Severity: SeverityMedium, Evidence: evidence + " (" + source + l.CheckedAt.UTC().Format("2006-01-02") + ")",
	}, true
}

// sshReplaced is said on a deep check whose password-login result a later check overturned.
const sshReplaced = "A newer SSH check found that port no longer takes a password, so that result is left out."

// SupersededSSHLogin is a stored deep check without the password-login results a later answer has overturned. An attempt that got
// no answer overturns nothing.
func SupersededSSHLogin(c models.DeepCheck, logins []models.SSHLogin) models.DeepCheck {
	overturned := func(f models.ScanFinding) bool {
		return f.Check == CheckSSHPasswordLogin && slices.ContainsFunc(logins, func(l models.SSHLogin) bool {
			return l.Device == f.Device && l.Port == f.Port && l.State != "" && l.CheckedAt.After(c.At) && sshLoginEvidence(l.State) == ""
		})
	}
	if !slices.ContainsFunc(c.Findings, overturned) {
		return c
	}
	c.Findings = slices.DeleteFunc(slices.Clone(c.Findings), overturned)
	c.Warnings = append(slices.Clone(c.Warnings), sshReplaced)
	return c
}

// WithSSHLogins makes the reporter ask SSH servers how they let people sign in (while the switch is on) and report the ones that
// take a password, from that check or the deep check, whichever answered last.
func (r *RunReporter) WithSSHLogins(s *SSHLogins) *RunReporter {
	r.ssh = s
	return r
}

// addSSHLogins appends the password-login findings. An answer is carried while the scan saw the device up and the port open, for as
// long as a deep check's results are.
func (r *RunReporter) addSSHLogins(ctx context.Context, workspaceID string, result *Result, devices []models.NetworkDevice) string {
	var note string
	skip := map[string]bool{}
	for _, d := range devices {
		if d.SkipSSHCheck {
			skip[d.IP] = true
		}
	}
	silent, err := r.ssh.Check(ctx, result.Hosts, skip)
	if err != nil {
		note = fmt.Sprintf("\n\n> Note: the SSH login check could not run (%v).", err)
	} else if len(silent) > 0 {
		note = fmt.Sprintf("\n\n> Note: the SSH login check got no answer from %s, so how they let people sign in is not checked tonight.", strings.Join(silent, ", "))
	}
	var deep []models.DeepCheck
	if r.deep != nil {
		deep, _ = r.deep.ReadDeepChecks(workspaceID) // a read that fails is already said by addDeepChecks
	}
	known, err := r.ssh.Known(deep)
	if err != nil {
		return note + fmt.Sprintf("\n\n> Note: the SSH login results could not be read (%v).", err)
	}
	now := r.now()
	for _, l := range known {
		f, ok := sshLoginFinding(l)
		if ok && now.Sub(l.CheckedAt) <= DeepCarryMaxAge && deviceAnswering(result.Hosts, l.Device) && portOpen(result.Hosts, f) {
			result.Findings = append(result.Findings, f)
		}
	}
	return note
}

// SSHLoginConfig reads and changes whether the nightly audit asks SSH servers which login methods they allow. It is off until the
// operator turns it on.
type SSHLoginConfig struct{ store PolicyStore }

func NewSSHLoginConfig(store PolicyStore) *SSHLoginConfig { return &SSHLoginConfig{store: store} }

// Enabled reports whether the nightly check is on.
func (c *SSHLoginConfig) Enabled() bool { return c.store.Get().SSHLoginChecksEnabled }

// Set switches it on or off.
func (c *SSHLoginConfig) Set(enabled bool) error {
	if err := c.store.Update(func(cfg *models.NetauditConfig) error {
		cfg.SSHLoginChecksEnabled = enabled
		return nil
	}); err != nil {
		return fmt.Errorf("failed to save the SSH login check setting: %w", err)
	}
	return nil
}
