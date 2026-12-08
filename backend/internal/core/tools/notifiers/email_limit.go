package notifiers

import (
	"sync"
	"time"
)

// Limits on mail sent by one connector, set in code. They guard the owner's mailbox and sender reputation against a
// loop that notifies without end. The state is package-level and keyed by connector name: connectors are rebuilt on every
// settings change, and a limiter held by the notifier would start again from zero each time.
const (
	emailPerHour = 30
	emailPerDay  = 200
)

var emailClock = time.Now

var emailSent = struct {
	sync.Mutex
	at map[string][]time.Time
}{at: map[string][]time.Time{}}

// emailAllow records one send for the connector and reports whether it is within the limits.
func emailAllow(name string) bool {
	now := emailClock()
	emailSent.Lock()
	defer emailSent.Unlock()
	kept := emailSent.at[name][:0]
	inHour := 0
	for _, t := range emailSent.at[name] {
		if now.Sub(t) < 24*time.Hour {
			kept = append(kept, t)
			if now.Sub(t) < time.Hour {
				inHour++
			}
		}
	}
	if inHour >= emailPerHour || len(kept) >= emailPerDay {
		emailSent.at[name] = kept
		return false
	}
	emailSent.at[name] = append(kept, now)
	return true
}
