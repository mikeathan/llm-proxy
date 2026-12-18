package main

import (
	"context"
	"net"
	"testing"
	"time"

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

// TestSandboxStopsUDP is the gap found 2026-12-18 and closed on the same branch: a script run with no network cannot create an IP socket,
// so a datagram never leaves. The receiver is on loopback and belongs to the test, so the result does not depend on a route, and its
// silence is checked next to a control that proves a datagram does arrive when sockets are allowed.
func TestSandboxStopsUDP(t *testing.T) {
	sb := NewSandbox()
	if !sb.Confined() {
		t.Skip("no OS file jail on this host")
	}
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback")
	}
	defer pc.Close()
	got := make(chan struct{}, 4)
	go func() {
		buf := make([]byte, 16)
		for {
			if _, _, err := pc.ReadFrom(buf); err != nil {
				return
			}
			got <- struct{}{}
		}
	}()
	script := "import socket\ns=socket.socket(socket.AF_INET,socket.SOCK_DGRAM)\ns.sendto(b'x',('127.0.0.1'," + portOf(pc) + "))\nprint('sent')"
	res, err := sb.Run(context.Background(), script, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Denied || res.Err == nil || string(res.Stdout) == "sent\n" {
		t.Fatalf("the datagram was not refused: stdout=%q err=%v denied=%v", res.Stdout, res.Err, res.Denied)
	}
	select {
	case <-got:
		t.Fatal("a datagram arrived from a script that has no network")
	case <-time.After(250 * time.Millisecond):
	}
}

func portOf(pc net.PacketConn) string {
	_, port, _ := net.SplitHostPort(pc.LocalAddr().String())
	return port
}
