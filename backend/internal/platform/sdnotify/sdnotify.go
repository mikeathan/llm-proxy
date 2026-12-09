// Package sdnotify tells systemd how the service is doing, over the datagram socket systemd names in NOTIFY_SOCKET
// (sd_notify(3)): READY once the service answers, WATCHDOG pings while its checks pass, STOPPING when it shuts down.
// With WatchdogSec set in the unit, systemd restarts a service whose pings stop, so a process that still runs but no
// longer answers is restarted the way a crashed one is. It needs no network route and no dependency. Not under systemd
// (no NOTIFY_SOCKET), every call does nothing.
package sdnotify

import (
	"context"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"llm-proxy/internal/platform/logging"
)

// The states sent to systemd.
const (
	Ready    = "READY=1"
	Ping     = "WATCHDOG=1"
	Stopping = "STOPPING=1"
)

const (
	// pingsPerWatchdog is how many pings fit in systemd's watchdog time: a single slow check does not get the
	// service restarted, two in a row in a 60 s watchdog still leave room for the third.
	pingsPerWatchdog = 3
	// readyPoll is how often the checks are tried while the service starts, before READY is sent.
	readyPoll = 200 * time.Millisecond
	// checkTimeout bounds one round of checks, so a hung check cannot hold the loop past the watchdog.
	checkTimeout = 5 * time.Second
)

// Notifier sends states to systemd. Its zero value (not under systemd) sends nothing.
type Notifier struct {
	socket   string
	interval time.Duration
}

// FromEnv reads what systemd set for this process: the socket, and the watchdog time when it is meant for this
// process (WATCHDOG_PID, when present, names it).
func FromEnv(getenv func(string) string) Notifier {
	n := Notifier{socket: getenv("NOTIFY_SOCKET")}
	if n.socket == "" {
		return Notifier{}
	}
	if pid := getenv("WATCHDOG_PID"); pid != "" && pid != strconv.Itoa(currentPID()) {
		return n
	}
	usec, err := strconv.ParseInt(getenv("WATCHDOG_USEC"), 10, 64)
	if err == nil && usec > 0 {
		n.interval = time.Duration(usec) * time.Microsecond / pingsPerWatchdog
	}
	return n
}

// Enabled reports whether the process runs under systemd's notify protocol.
func (n Notifier) Enabled() bool { return n.socket != "" }

// WatchdogInterval is how often to ping, or zero when the unit sets no watchdog.
func (n Notifier) WatchdogInterval() time.Duration { return n.interval }

// Send sends one state. Not under systemd it does nothing.
func (n Notifier) Send(state string) error {
	if n.socket == "" {
		return nil
	}
	name := n.socket
	if strings.HasPrefix(name, "@") { // an abstract socket
		name = "\x00" + name[1:]
	}
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: name, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write([]byte(state))
	return err
}

// Watch sends READY once check first passes, then a ping every interval while check passes (none when interval is
// zero), and STOPPING when ctx ends. A failed check sends no ping and is logged: if checks keep failing, systemd's
// watchdog restarts the service. It returns when ctx ends.
func Watch(ctx context.Context, n Notifier, check func(context.Context) error, interval time.Duration) {
	if !n.Enabled() {
		return
	}
	defer n.send(Stopping)
	if !waitReady(ctx, check) {
		return
	}
	n.send(Ready)
	if interval <= 0 {
		<-ctx.Done()
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := run(ctx, check); err != nil {
				logging.Warn("watchdog check failed; no ping sent", "error", err)
				continue
			}
			n.send(Ping)
		}
	}
}

// waitReady tries check until it passes, and reports false if ctx ends first.
func waitReady(ctx context.Context, check func(context.Context) error) bool {
	for {
		if run(ctx, check) == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(readyPoll):
		}
	}
}

// run is one round of checks within checkTimeout.
func run(ctx context.Context, check func(context.Context) error) error {
	cctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return check(cctx)
}

// send sends a state and logs a failure: systemd not hearing one is not a reason to stop the service.
func (n Notifier) send(state string) {
	if err := n.Send(state); err != nil {
		logging.Warn("could not notify systemd", "state", state, "error", err)
	}
}

func currentPID() int { return os.Getpid() }
