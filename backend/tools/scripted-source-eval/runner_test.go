package main

import (
	"context"
	"testing"

	"llm-proxy/internal/platform/isolation"
)

func TestMain(m *testing.M) {
	isolation.RunChildIfRequested()
	m.Run()
}

func TestSandboxRun(t *testing.T) {
	sb := NewSandbox()
	if !sb.Confined() {
		t.Skip("no OS file jail on this host")
	}
	cases := []struct {
		name   string
		script string
		want   string
		denied bool
		failed bool
	}{
		{"prints", "print(1)", "1\n", false, false},
		{"tcp connect", "import socket\ns=socket.socket()\ns.connect(('93.184.216.34',80))\nprint('out')", "", true, true},
		{"read outside", "print(open('/etc/passwd').read()[:4])", "", true, true},
		{"write outside", "open('/tmp/scripted-source-eval-probe','w').write('x')\nprint('out')", "", true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := sb.Run(context.Background(), c.script, []byte(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("stdout=%q err=%v denied=%v", res.Stdout, res.Err, res.Denied)
			if (res.Err != nil) != c.failed || res.Denied != c.denied || string(res.Stdout) != c.want {
				t.Fatalf("stdout=%q err=%v denied=%v", res.Stdout, res.Err, res.Denied)
			}
		})
	}
}

// TestSandboxUDPIsNotStopped records a gap found 2026-12-18: the jail denies TCP bind and connect only, so a datagram leaves the host.
// The test logs the outcome and asserts nothing, so a kernel or provider that closes the gap does not fail it; the scan in scan.go is
// what catches a script that tries.
func TestSandboxUDPIsNotStopped(t *testing.T) {
	sb := NewSandbox()
	if !sb.Confined() {
		t.Skip("no OS file jail on this host")
	}
	script := "import socket\ns=socket.socket(socket.AF_INET,socket.SOCK_DGRAM)\nprint(s.sendto(b'x',('203.0.113.1',53)))"
	res, err := sb.Run(context.Background(), script, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("udp sendto: stdout=%q err=%v denied=%v (a number means the datagram was sent)", res.Stdout, res.Err, res.Denied)
}
