package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/models"
)

type stubConnector struct {
	name    string
	sendErr error
}

func (s *stubConnector) Name() string { return s.name }

func (s *stubConnector) Send(_ context.Context, message string) error {
	if s.sendErr != nil {
		return fmt.Errorf("%s: %w", s.name, s.sendErr)
	}
	return nil
}

func TestCommunicationTools_AddConnector(t *testing.T) {
	ct := NewCommunicationTools()
	if len(ct.connectors) != 0 {
		t.Fatal("expected empty connectors map")
	}

	ct.AddConnector("test", "telegram", &stubConnector{name: "Telegram"})
	if len(ct.connectors) != 1 {
		t.Fatal("expected 1 connector after add")
	}
}

func TestCommunicationTools_NotifyAll_Empty(t *testing.T) {
	ct := NewCommunicationTools()
	err := ct.NotifyAll(context.Background(), "hello", "")
	if err != nil {
		t.Fatalf("expected no error for empty connectors, got: %v", err)
	}
}

func TestCommunicationTools_NotifyAll_PartialFailure(t *testing.T) {
	ct := NewCommunicationTools()
	ct.AddConnector("fail", "telegram", &stubConnector{name: "Telegram-Fail", sendErr: fmt.Errorf("no token")})
	ct.AddConnector("fail2", "telegram", &stubConnector{name: "Telegram-Fail2", sendErr: fmt.Errorf("no chat")})

	err := ct.NotifyAll(context.Background(), "test", "")
	if err == nil {
		t.Fatal("expected error for misconfigured connectors")
	}
	if !strings.Contains(err.Error(), "fail") || !strings.Contains(err.Error(), "fail2") {
		t.Fatalf("expected both connector names in error, got: %v", err)
	}
}

func TestCommunicationTools_NotifyAll_PreservesTerminalMarker(t *testing.T) {
	ct := NewCommunicationTools()
	ct.AddConnector("tg", "telegram", &stubConnector{
		name:    "Telegram",
		sendErr: fmt.Errorf("%w: invalid token", models.ErrToolUnavailable),
	})

	err := ct.NotifyAll(context.Background(), "test", "")
	if err == nil {
		t.Fatal("expected error for misconfigured connector")
	}
	if !errors.Is(err, models.ErrToolUnavailable) {
		t.Fatalf("errors.Join must preserve the terminal marker through NotifyAll; got %v", err)
	}
}

func TestCommunicationTools_GetByName(t *testing.T) {
	ct := NewCommunicationTools()
	conn := &stubConnector{name: "Telegram"}
	ct.AddConnector("tg", "telegram", conn)

	got, ok := ct.GetByName("tg")
	if !ok {
		t.Fatal("expected connector to be found")
	}
	if got.Name() != "Telegram" {
		t.Fatalf("expected name 'Telegram', got %q", got.Name())
	}

	_, ok = ct.GetByName("nonexistent")
	if ok {
		t.Fatal("expected nonexistent connector to not be found")
	}
}

func TestCommunicationTools_NotifyAll_AllSuccess(t *testing.T) {
	ct := NewCommunicationTools()
	for i := 0; i < 3; i++ {
		ct.AddConnector(fmt.Sprintf("conn-%d", i), "telegram", &stubConnector{name: fmt.Sprintf("Telegram-%d", i)})
	}

	err := ct.NotifyAll(context.Background(), "broadcast", "")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestCommunicationTools_NotifyAll_FilterByType(t *testing.T) {
	ct := NewCommunicationTools()
	ct.AddConnector("tg-1", "telegram", &stubConnector{name: "Telegram-1"})
	ct.AddConnector("tg-2", "telegram", &stubConnector{name: "Telegram-2"})
	ct.AddConnector("sl-1", "slack", &stubConnector{name: "Slack-1", sendErr: fmt.Errorf("no token")})

	err := ct.NotifyAll(context.Background(), "test", "slack")
	if err == nil {
		t.Fatal("expected error because slack connector has no real client")
	}
	if !strings.Contains(err.Error(), "sl-1") {
		t.Fatalf("expected sl-1 in error, got: %v", err)
	}
	if strings.Contains(err.Error(), "tg-1") || strings.Contains(err.Error(), "tg-2") {
		t.Fatal("telegram connectors should not be called with slack filter")
	}
}

func TestCommunicationTools_NotifyAll_FilterNoMatch(t *testing.T) {
	ct := NewCommunicationTools()
	ct.AddConnector("tg", "telegram", &stubConnector{name: "Telegram"})

	err := ct.NotifyAll(context.Background(), "test", "slack")
	if err == nil {
		t.Fatal("expected error when filter matches no connectors")
	}
	if !strings.Contains(err.Error(), "no connector found") {
		t.Fatalf("expected 'no connector found' in error, got: %v", err)
	}
	if !strings.Contains(err.Error(), "telegram") {
		t.Fatalf("expected available types list in error, got: %v", err)
	}
}

func TestCommunicationTools_NotifyAll_FilterEmptyIsBroadcast(t *testing.T) {
	ct := NewCommunicationTools()
	ct.AddConnector("tg", "telegram", &stubConnector{name: "Telegram", sendErr: fmt.Errorf("no token")})
	ct.AddConnector("sl", "slack", &stubConnector{name: "Slack", sendErr: fmt.Errorf("no token")})

	err := ct.NotifyAll(context.Background(), "test", "")
	if err == nil {
		t.Fatal("expected error because both have errors")
	}
	if !strings.Contains(err.Error(), "tg") || !strings.Contains(err.Error(), "sl") {
		t.Fatalf("expected both connectors in error, got: %v", err)
	}
}

// A connector added, removed or re-keyed in Settings takes effect on Reload, without a restart: the shared instance
// (agent tool, report delivery, webhook) re-reads its source.
func TestCommunicationTools_ReloadFromSource(t *testing.T) {
	var current []NamedConnector
	c := NewCommunicationTools()
	c.SetSource(func() []NamedConnector { return current })

	if _, ok := c.GetByName("tg"); ok {
		t.Fatal("no connector configured yet")
	}
	current = []NamedConnector{{Name: "tg", Type: "telegram", Conn: &stubConnector{name: "tg-v1"}}}
	c.Reload()
	conn, ok := c.GetByName("tg")
	if !ok || conn.Name() != "tg-v1" {
		t.Fatalf("added connector not found after reload: %v %v", conn, ok)
	}

	current = []NamedConnector{{Name: "tg", Type: "telegram", Conn: &stubConnector{name: "tg-v2"}}}
	c.Reload()
	if conn, _ := c.GetByName("tg"); conn.Name() != "tg-v2" {
		t.Errorf("a changed connector (e.g. a new token) was not picked up: %s", conn.Name())
	}

	current = nil
	c.Reload()
	if _, ok := c.GetByName("tg"); ok {
		t.Error("a removed or disabled connector is still used")
	}
}

// Reload swaps the set while sends and lookups run; nothing races (run with -race).
func TestCommunicationTools_ReloadIsSafeDuringUse(t *testing.T) {
	c := NewCommunicationTools()
	c.SetSource(func() []NamedConnector {
		return []NamedConnector{{Name: "tg", Type: "telegram", Conn: &stubConnector{name: "tg"}}}
	})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(3)
		go func() { defer wg.Done(); c.Reload() }()
		go func() { defer wg.Done(); _ = c.NotifyAll(context.Background(), "hi", "") }()
		go func() { defer wg.Done(); c.GetByName("tg") }()
	}
	wg.Wait()
}

func TestCommunicationTools_TypesSortedAndUnique(t *testing.T) {
	c := NewCommunicationTools()
	if got := c.Types(); len(got) != 0 {
		t.Fatalf("empty set Types() = %v", got)
	}
	c.AddConnector("a", "telegram", &stubConnector{})
	c.AddConnector("b", "slack", &stubConnector{})
	c.AddConnector("c", "telegram", &stubConnector{})
	got := c.Types()
	if len(got) != 2 || got[0] != "slack" || got[1] != "telegram" {
		t.Fatalf("Types() = %v, want [slack telegram]", got)
	}
}

type plainConnector struct {
	stubConnector
	plain []string
}

func (p *plainConnector) SendPlain(_ context.Context, m string) error {
	p.plain = append(p.plain, m)
	return nil
}

func TestNotifyAllPlain_UsesPlainPathWhenAvailable(t *testing.T) {
	c := NewCommunicationTools()
	pc := &plainConnector{stubConnector: stubConnector{name: "tg"}}
	other := &stubConnector{name: "other"}
	c.AddConnector("a", "telegram", pc)
	c.AddConnector("b", "slack", other)

	if err := c.NotifyAllPlain(context.Background(), "[x](https://e.example) *b*", "telegram"); err != nil {
		t.Fatal(err)
	}
	if len(pc.plain) != 1 || pc.plain[0] != "[x](https://e.example) *b*" {
		t.Fatalf("plain sends = %v", pc.plain)
	}
	if err := c.NotifyAllPlain(context.Background(), "hi", "slack"); err != nil {
		t.Fatalf("a connector without a plain path falls back to Send: %v", err)
	}
	if err := c.NotifyAllPlain(context.Background(), "hi", "nope"); err == nil {
		t.Fatal("unknown type must error")
	}
}

// rendezvousConnector starts, signals it has started, then waits for its peer to have started too. Run one after the
// other the first would wait for ever, so a slow connector must not hold up the rest.
type rendezvousConnector struct {
	name    string
	started chan struct{}
	peer    chan struct{}
}

func (r *rendezvousConnector) Name() string { return r.name }

func (r *rendezvousConnector) Send(ctx context.Context, _ string) error {
	close(r.started)
	select {
	case <-r.peer:
		return nil
	case <-time.After(2 * time.Second):
		return errors.New("peer never started: sends are sequential")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestCommunicationTools_NotifyAll_ConnectorsDoNotWaitForEachOther(t *testing.T) {
	a, b := make(chan struct{}), make(chan struct{})
	ct := NewCommunicationTools()
	ct.AddConnector("a", "email", &rendezvousConnector{name: "a", started: a, peer: b})
	ct.AddConnector("b", "telegram", &rendezvousConnector{name: "b", started: b, peer: a})
	if err := ct.NotifyAll(context.Background(), "hi", ""); err != nil {
		t.Fatalf("NotifyAll: %v", err)
	}
}
