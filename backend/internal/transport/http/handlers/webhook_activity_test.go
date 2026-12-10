package handlers

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestWebhookActivity_RemembersTheLastDeliveryAndVerify(t *testing.T) {
	a := NewWebhookActivity()
	at := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return at }
	if d, v := a.Snapshot("tg"); !d.IsZero() || v != nil {
		t.Fatal("nothing is known before a call")
	}
	a.Delivered("tg")
	a.Verified("tg", WebhookVerified{Code: "timeout", Buttons: true})
	d, v := a.Snapshot("tg")
	if !d.Equal(at) || v == nil || v.Code != "timeout" || !v.At.Equal(at) {
		t.Fatalf("snapshot = %v %+v", d, v)
	}
	v.Code = "changed"
	if _, again := a.Snapshot("tg"); again.Code != "timeout" {
		t.Error("a snapshot must be a copy")
	}
}

func TestWebhookActivity_IsBoundedAndForgetsRemovedConnectors(t *testing.T) {
	a := NewWebhookActivity()
	for i := 0; i < maxTrackedWebhooks+20; i++ {
		a.Delivered(fmt.Sprintf("c%d", i))
	}
	if len(a.records) != maxTrackedWebhooks {
		t.Fatalf("records = %d, want %d", len(a.records), maxTrackedWebhooks)
	}
	a.Forget(func(n string) bool { return n == "c0" })
	if len(a.records) != 1 {
		t.Fatalf("after Forget: %d", len(a.records))
	}
}

func TestWebhookActivity_NilIsHarmless(t *testing.T) {
	var a *WebhookActivity
	a.Delivered("x")
	a.Verified("x", WebhookVerified{})
	a.Forget(func(string) bool { return false })
	if d, v := a.Snapshot("x"); !d.IsZero() || v != nil {
		t.Fatal("nil activity knows nothing")
	}
}

func TestWebhookActivity_ConcurrentUse(t *testing.T) {
	a := NewWebhookActivity()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				a.Delivered("tg")
				a.Verified("tg", WebhookVerified{})
				a.Snapshot("tg")
			}
		}()
	}
	wg.Wait()
}
