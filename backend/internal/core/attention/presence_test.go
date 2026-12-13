package attention

import (
	"testing"
	"time"
)

func TestPresenceRemembersTheLastChannelWithinTheWindow(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	p := NewPresence(func() time.Time { return now })
	if _, ok := p.Recent(30 * time.Minute); ok {
		t.Fatal("nothing was noted yet")
	}
	p.Note("telegram-main")
	now = now.Add(10 * time.Minute)
	p.Note("mail")
	now = now.Add(20 * time.Minute)
	if name, ok := p.Recent(30 * time.Minute); !ok || name != "mail" {
		t.Fatalf("recent = %q, %v; want the last channel noted", name, ok)
	}
	now = now.Add(11 * time.Minute)
	if _, ok := p.Recent(30 * time.Minute); ok {
		t.Fatal("a stale channel must fall back to the default")
	}
}

func TestPresenceIsOffForANonPositiveWindowAndIgnoresAnEmptyName(t *testing.T) {
	p := NewPresence(time.Now)
	p.Note("")
	p.Note("mail")
	if _, ok := p.Recent(0); ok {
		t.Fatal("a zero window is off")
	}
	var nilPresence *Presence
	nilPresence.Note("x")
	if _, ok := nilPresence.Recent(time.Hour); ok {
		t.Fatal("a nil Presence notes nothing")
	}
}

func TestRoutePointsABroadcastAtThePresentChannelOnly(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	p := NewPresence(func() time.Time { return now })
	p.Note("tg")
	window := 30 * time.Minute
	exists := func(name string) bool { return name == "tg" }
	got, ok := p.Route(Delivery{Body: "hi", Plain: true}, window, exists)
	if !ok || got.Connector != "tg" || !got.ByName || got.Body != "hi" || !got.Plain {
		t.Fatalf("a broadcast should go to the present channel: %+v, %v", got, ok)
	}
	for name, d := range map[string]Delivery{
		"a type the caller chose": {Body: "x", Connector: "telegram"},
		"a named connector":       {Body: "x", Connector: "mail", ByName: true},
		"the digest":              {Body: "x", Digest: true},
	} {
		if _, ok := p.Route(d, window, exists); ok {
			t.Errorf("%s must keep its own target", name)
		}
	}
	if _, ok := p.Route(Delivery{Body: "x"}, window, func(string) bool { return false }); ok {
		t.Error("a channel that is no longer configured falls back to every connector")
	}
	now = now.Add(time.Hour)
	if _, ok := p.Route(Delivery{Body: "x"}, window, exists); ok {
		t.Error("a stale channel falls back to every connector")
	}
}
