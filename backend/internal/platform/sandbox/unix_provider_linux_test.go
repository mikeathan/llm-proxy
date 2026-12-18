//go:build linux

package sandbox

import (
	"os/exec"
	"strings"
	"testing"
)

func wrapped(t *testing.T, p Provider, ws WorkspaceView) []string {
	t.Helper()
	ws.RootPath = t.TempDir()
	cmd := exec.Command("true")
	cmd.Env = []string{"PATH=/usr/bin"}
	if err := p.Wrap(cmd, ws); err != nil {
		t.Fatalf("Wrap: %v", err)
	}
	return cmd.Env
}

func hasMarker(env []string) bool {
	for _, kv := range env {
		if kv == unixDenyEnvVar+"=1" {
			return true
		}
	}
	return false
}

// A child gets no Unix sockets unless the spawn site or the operator says it may: the zero value of every switch is "denied".
func TestWrap_DeniesUnixSocketsUnlessSomeoneAllowsThem(t *testing.T) {
	if _, err := landlockABI(); err != nil {
		t.Skipf("Landlock unavailable: %v", err)
	}
	if !socketDenySupported() {
		t.Skip("this architecture cannot express the Unix-socket denial")
	}
	if env := wrapped(t, landlockProvider{}, WorkspaceView{}); !hasMarker(env) {
		t.Error("a default spawn must carry the denial")
	}
	if env := wrapped(t, landlockProvider{}, WorkspaceView{AllowUnixSockets: true}); hasMarker(env) {
		t.Error("a spawn site that needs Unix sockets (a program that talks to D-Bus) must be able to allow them for itself")
	}
	if env := wrapped(t, landlockProvider{allowUnixSockets: true}, WorkspaceView{}); hasMarker(env) {
		t.Error("the operator's setting must lift the denial for every child")
	}
}

func TestEffective_SaysWhetherUnixSocketsAreDenied(t *testing.T) {
	if _, err := landlockABI(); err != nil {
		t.Skipf("Landlock unavailable: %v", err)
	}
	deny := landlockProvider{}.Effective().UnixSockets
	allow := landlockProvider{allowUnixSockets: true}.Effective().UnixSockets
	if socketDenySupported() {
		if deny.Mechanism != EnforcementSeccomp {
			t.Errorf("denied surface = %+v, want seccomp", deny)
		}
	} else if deny.Mechanism != EnforcementNone || deny.Reason == "" {
		t.Errorf("an architecture that cannot deny must say so, got %+v", deny)
	}
	if allow.Mechanism != EnforcementNone || !strings.Contains(allow.Reason, "allowed") {
		t.Errorf("allowed surface = %+v, want none with the reason that the operator allows them", allow)
	}
}

func envHas(env []string, marker string) bool {
	for _, kv := range env {
		if kv == marker+"=1" {
			return true
		}
	}
	return false
}

// The IP denial follows the spawn's network switch and nothing else: not the kernel's Landlock ABI, not the Unix-socket switches. A
// child that keeps the network is never given it, and a child that loses the network loses UDP and every other IP socket with it.
func TestRunnerEnv_TheIPDenialFollowsOnlyTheNetworkSwitch(t *testing.T) {
	if !socketDenySupported() {
		t.Skip("this architecture cannot express the socket denial")
	}
	cases := []struct {
		name         string
		lp           landlockProvider
		ws           WorkspaceView
		abi          int
		wantIP, want bool
	}{
		{"network on", landlockProvider{}, WorkspaceView{NetworkOn: true}, 4, false, true},
		{"network off", landlockProvider{}, WorkspaceView{}, 4, true, true},
		{"network off, old kernel", landlockProvider{}, WorkspaceView{}, 1, true, true},
		{"network off, spawn allows unix", landlockProvider{}, WorkspaceView{AllowUnixSockets: true}, 4, true, false},
		{"network off, operator allows unix", landlockProvider{allowUnixSockets: true}, WorkspaceView{}, 4, true, false},
		{"network on, operator allows unix", landlockProvider{allowUnixSockets: true}, WorkspaceView{NetworkOn: true}, 4, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := c.lp.runnerEnv(Profile{}, c.ws, c.abi)
			if got := envHas(env, inetDenyEnvVar); got != c.wantIP {
				t.Errorf("IP denial marker = %v, want %v", got, c.wantIP)
			}
			if got := envHas(env, unixDenyEnvVar); got != c.want {
				t.Errorf("Unix denial marker = %v, want %v", got, c.want)
			}
		})
	}
}

// Effective must say what is enforced: the IP denial is seccomp, covers UDP, and does not wait for a new kernel.
func TestEffective_NetworkNamesTheSocketDenial(t *testing.T) {
	if _, err := landlockABI(); err != nil {
		t.Skipf("Landlock unavailable: %v", err)
	}
	net := landlockProvider{}.Effective().Network
	if !socketDenySupported() {
		return
	}
	if net.Mechanism != EnforcementSeccomp {
		t.Fatalf("network = %+v, want seccomp", net)
	}
	for _, word := range []string{"UDP", "AF_INET"} {
		if !strings.Contains(net.Reason, word) {
			t.Errorf("reason %q should name %s", net.Reason, word)
		}
	}
	if strings.Contains(net.Reason, "UDP sendto not covered") {
		t.Errorf("reason %q still says UDP is not covered", net.Reason)
	}
}
