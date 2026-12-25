package isolation_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/platform/isolation"
)

// What a shell in the jail tries, named by portProbeVar and aimed at the address in portProbeArg.
const (
	portProbeVar = "PORT_PROBE"
	portProbeArg = "PORT_PROBE_ARG"

	actionTCP    = "tcp"
	actionUDP    = "udp"
	actionMPTCP  = "mptcp" // a socket Landlock's port rule does not see
	actionListen = "listen"

	probeTimeout = 2 * time.Second
	childTimeout = 20 * time.Second
)

// TestShellPortsHelper is the command in the jail: it does one thing and prints whether it was allowed.
func TestShellPortsHelper(t *testing.T) {
	arg := os.Getenv(portProbeArg)
	var err error
	switch os.Getenv(portProbeVar) {
	case "":
		return
	case actionTCP:
		err = connect(net.Dialer{}, arg)
	case actionMPTCP:
		d := net.Dialer{}
		d.SetMultipathTCP(true) // falls back to TCP where the socket is refused, and Landlock decides then
		err = connect(d, arg)
	case actionUDP:
		var c net.Conn
		if c, err = net.Dial("udp", arg); err == nil {
			_, err = c.Write([]byte("probe"))
			_ = c.Close()
		}
	case actionListen:
		var ln net.Listener
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err == nil {
			_ = ln.Close()
		}
	}
	fmt.Println("ALLOWED", err == nil)
}

func connect(d net.Dialer, addr string) error {
	d.Timeout = probeTimeout
	c, err := d.Dial("tcp", addr)
	if err != nil {
		return err
	}
	return c.Close()
}

// shellProbe runs one action in the jail and returns whether it was allowed. shell marks it as an agent's command; the limit is for those only.
func shellProbe(t *testing.T, limit isolation.PortLimit, shell bool, action, arg string) bool {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), childTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestShellPortsHelper$")
	root := t.TempDir()
	cmd.Dir = root
	cmd.Env = []string{portProbeVar + "=" + action, portProbeArg + "=" + arg, "HOME=" + root, "TMPDIR=" + root, "PATH=/usr/bin:/bin"}
	view := isolation.WorkspaceView{RootPath: root, NetworkOn: true, ReadPaths: []string{exe}, AgentShell: shell}
	if err := isolation.New(isolation.Config{Filesystem: true, ShellPorts: limit}).Wrap(cmd, view); err != nil {
		t.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "ALLOWED ") {
		t.Fatalf("%s: %v\n%s", action, err, out)
	}
	return strings.Contains(string(out), "ALLOWED true")
}

func acceptAll(t *testing.T) (addr string, port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback")
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	return ln.Addr().String(), ln.Addr().(*net.TCPAddr).Port
}

// A shell with its network on cannot reach the service's port by any kind of socket, can reach the others, and with the proxy as its only port
// reaches nothing else. A guarded program is not limited: the audit's scanner must be able to look at that port.
func TestShellPorts(t *testing.T) {
	own, ownPort := acceptAll(t)
	other, otherPort := acceptAll(t)
	except, only := isolation.PortLimit{Except: ownPort}, isolation.PortLimit{Only: otherPort}
	if state := isolation.New(isolation.Config{Filesystem: true, ShellPorts: except}).Effective().ShellPorts; state.Mechanism == isolation.EnforcementNone {
		if state.Reason == "" {
			t.Fatal("the host limits nothing and gives no reason")
		}
		t.Skipf("not enforced on this host: %s", state.Reason)
	}

	for _, c := range []struct {
		name, action, arg string
		limit             isolation.PortLimit
		shell, want       bool
	}{
		{"no limit (control)", actionTCP, own, isolation.PortLimit{}, true, true},
		{"the service's port", actionTCP, own, except, true, false},
		{"the service's port over MPTCP", actionMPTCP, own, except, true, false},
		{"another port", actionTCP, other, except, true, true},
		{"a datagram", actionUDP, "127.0.0.1:" + strconv.Itoa(otherPort), except, true, true},
		{"a server of its own", actionListen, "", except, true, true},
		{"a guarded program looking at the service's port", actionTCP, own, except, false, true},
		{"proxy only: the proxy", actionTCP, other, only, true, true},
		{"proxy only: another port", actionTCP, own, only, true, false},
		{"proxy only: another port over MPTCP", actionMPTCP, own, only, true, false},
		{"proxy only: a datagram, to the proxy's own port too", actionUDP, other, only, true, false},
		{"proxy only: a server of its own", actionListen, "", only, true, true},
	} {
		if got := shellProbe(t, c.limit, c.shell, c.action, c.arg); got != c.want {
			t.Errorf("%s: allowed = %v, want %v", c.name, got, c.want)
		}
	}
}
