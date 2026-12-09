package sdnotify

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// listen opens a datagram socket like the one systemd hands a service, and returns its path and a reader of what arrives.
func listen(t *testing.T) (string, func() string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notify.sock")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return path, func() string {
		buf := make([]byte, 256)
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, err := conn.Read(buf)
		if err != nil {
			return "read failed: " + err.Error()
		}
		return string(buf[:n])
	}
}

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestFromEnv(t *testing.T) {
	pid := strconv.Itoa(currentPID())
	cases := []struct {
		name         string
		vars         map[string]string
		wantEnabled  bool
		wantInterval time.Duration
	}{
		{name: "not under systemd", vars: map[string]string{}},
		{name: "notify only", vars: map[string]string{"NOTIFY_SOCKET": "/run/x"}, wantEnabled: true},
		{name: "watchdog, a third of its time", vars: map[string]string{"NOTIFY_SOCKET": "/run/x", "WATCHDOG_USEC": "60000000", "WATCHDOG_PID": pid}, wantEnabled: true, wantInterval: 20 * time.Second},
		{name: "watchdog meant for another process", vars: map[string]string{"NOTIFY_SOCKET": "/run/x", "WATCHDOG_USEC": "60000000", "WATCHDOG_PID": "1"}, wantEnabled: true},
		{name: "unreadable watchdog time", vars: map[string]string{"NOTIFY_SOCKET": "/run/x", "WATCHDOG_USEC": "soon"}, wantEnabled: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := FromEnv(env(tc.vars))
			if n.Enabled() != tc.wantEnabled || n.WatchdogInterval() != tc.wantInterval {
				t.Fatalf("enabled = %v, interval = %v; want %v, %v", n.Enabled(), n.WatchdogInterval(), tc.wantEnabled, tc.wantInterval)
			}
		})
	}
}

func TestSend(t *testing.T) {
	path, read := listen(t)
	n := FromEnv(env(map[string]string{"NOTIFY_SOCKET": path}))
	if err := n.Send(Ready); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != Ready {
		t.Fatalf("systemd got %q, want %q", got, Ready)
	}
	// Not under systemd: nothing to send and no error.
	if err := FromEnv(env(nil)).Send(Ready); err != nil {
		t.Fatalf("send with no socket = %v, want nil", err)
	}
}

// Ready is sent once the checks first pass; then a ping only after a passing check; Stopping when the context ends.
func TestWatch(t *testing.T) {
	path, read := listen(t)
	n := FromEnv(env(map[string]string{"NOTIFY_SOCKET": path}))
	var calls atomic.Int32
	check := func(context.Context) error {
		switch calls.Add(1) {
		case 1: // still starting
			return errors.New("not serving yet")
		case 3: // a failed check sends no ping
			return errors.New("database: closed")
		}
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { Watch(ctx, n, check, 10*time.Millisecond); close(done) }()

	if got := read(); got != Ready {
		t.Fatalf("first message = %q, want %q", got, Ready)
	}
	if got := read(); got != Ping {
		t.Fatalf("second message = %q, want %q", got, Ping)
	}
	cancel()
	<-done
	for {
		got := read()
		if got == Stopping {
			break
		}
		if got != Ping {
			t.Fatalf("message = %q, want pings then %q", got, Stopping)
		}
	}
	if calls.Load() < 4 {
		t.Fatalf("check ran %d times, want the failed one skipped and later ones pinging", calls.Load())
	}
}

// Without a watchdog the loop sends Ready once the service answers and Stopping at the end, and no pings.
func TestWatch_NoWatchdog(t *testing.T) {
	path, read := listen(t)
	n := FromEnv(env(map[string]string{"NOTIFY_SOCKET": path}))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { Watch(ctx, n, func(context.Context) error { return nil }, 0); close(done) }()
	if got := read(); got != Ready {
		t.Fatalf("first message = %q, want %q", got, Ready)
	}
	cancel()
	<-done
	if got := read(); got != Stopping {
		t.Fatalf("message = %q, want %q", got, Stopping)
	}
}
