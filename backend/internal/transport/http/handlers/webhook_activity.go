package handlers

import (
	"sync"
	"time"
)

// maxTrackedWebhooks bounds the record: one entry per connector name, and a name is dropped from it with its connector.
const maxTrackedWebhooks = 64

// WebhookVerified is what the last "Verify" of a webhook found at Telegram, kept so the Exposure card can show it without
// calling Telegram when the page loads.
type WebhookVerified struct {
	At      time.Time `json:"at"`
	Code    string    `json:"code,omitempty"`
	Pending int       `json:"pending"`
	// Buttons is false when Telegram does not deliver button presses (the webhook predates approval buttons).
	Buttons bool `json:"buttons"`
}

type webhookRecord struct {
	delivered time.Time
	verified  *WebhookVerified
}

// WebhookActivity is what this process knows about each webhook without asking Telegram: when a call last passed the secret
// check (WebhookHandler writes it) and the result of the last Verify (the admin handler writes it). The Exposure card reads
// it. It is in memory only: after a restart it is empty until the next call. The app layer creates the one shared value.
type WebhookActivity struct {
	mu      sync.Mutex
	records map[string]*webhookRecord
	now     func() time.Time
}

func NewWebhookActivity() *WebhookActivity {
	return &WebhookActivity{records: map[string]*webhookRecord{}, now: time.Now}
}

func (a *WebhookActivity) record(name string) *webhookRecord {
	rec, ok := a.records[name]
	if !ok {
		if len(a.records) >= maxTrackedWebhooks {
			return &webhookRecord{} // a table at its bound drops the newcomer instead of growing
		}
		rec = &webhookRecord{}
		a.records[name] = rec
	}
	return rec
}

// Delivered notes an authenticated call for the connector. A nil receiver ignores it, so handlers built without one work.
func (a *WebhookActivity) Delivered(name string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record(name).delivered = a.now()
}

// Verified notes the result of a Verify.
func (a *WebhookActivity) Verified(name string, v WebhookVerified) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if v.At.IsZero() {
		v.At = a.now()
	}
	a.record(name).verified = &v
}

// Snapshot returns the last delivery and last Verify of a connector (zero and nil when there is none).
func (a *WebhookActivity) Snapshot(name string) (time.Time, *WebhookVerified) {
	if a == nil {
		return time.Time{}, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	rec, ok := a.records[name]
	if !ok {
		return time.Time{}, nil
	}
	var v *WebhookVerified
	if rec.verified != nil {
		c := *rec.verified
		v = &c
	}
	return rec.delivered, v
}

// Forget drops the records of connectors that are no longer configured.
func (a *WebhookActivity) Forget(keep func(name string) bool) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for name := range a.records {
		if !keep(name) {
			delete(a.records, name)
		}
	}
}
